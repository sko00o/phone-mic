#include "audio.h"
#include <CoreAudio/CoreAudio.h>
#include <stdatomic.h>
#include <math.h>
#include <string.h>
#include <stdbool.h>

// Exactly one serialized network producer and one real-time Core Audio consumer.
// Only the consumer advances readAt. No allocations, locks or syscalls on the audio thread.
enum { CAPACITY = 32768, TARGET = 2880, HIGH = 7680 };
static float ring[CAPACITY];
static _Atomic uint64_t readAt, writeAt, played, drops, underruns, flushAt;
static bool primed;
static AudioDeviceID output, microphone, previous;
static AudioDeviceIOProcID callback;
static AudioObjectPropertyAddress inputAddress = {kAudioHardwarePropertyDefaultInputDevice,kAudioObjectPropertyScopeGlobal,0};
static AudioDeviceID findByUID(CFStringRef uid) {
    AudioObjectPropertyAddress key={kAudioHardwarePropertyTranslateUIDToDevice,kAudioObjectPropertyScopeGlobal,0};
    AudioDeviceID id=0;
    UInt32 size=sizeof(id);
    if(AudioObjectGetPropertyData(kAudioObjectSystemObject,&key,sizeof(uid),&uid,&size,&id) || !id) return 0;
    // Fail closed. Never play microphone data to a speaker even on device removal.
    key.mSelector=kAudioDevicePropertyDeviceUID;
    CFStringRef found=NULL;
    size=sizeof(found);
    if(AudioObjectGetPropertyData(id,&key,0,NULL,&size,&found) || !found)return 0;
    bool ok=CFEqual(uid,found);
    CFRelease(found);
    return ok?id:0;
}
static AudioDeviceID currentInput(void) {
    AudioDeviceID id=0;
    UInt32 size=sizeof(id);
    return AudioObjectGetPropertyData(kAudioObjectSystemObject,&inputAddress,0,NULL,&size,&id)?0:id;
}
int pm_device(void) {
    return findByUID(CFSTR("PhoneMic_UID"))!=0 && findByUID(CFSTR("PhoneMic_2_UID"))!=0;
}
// Only check whether the public input is open. Do not enumerate clients
// or access any audio samples from the Mac.
int pm_in_use(void) {
    AudioDeviceID input = findByUID(CFSTR("PhoneMic_UID"));
    if(!input)return -1;
    AudioObjectPropertyAddress a={kAudioDevicePropertyDeviceIsRunningSomewhere,kAudioObjectPropertyScopeGlobal,0};
    UInt32 value=0, size=sizeof(value);
    if(AudioObjectGetPropertyData(input,&a,0,NULL,&size,&value))return -1;
    return value ? 1 : 0;
}
int pm_default(void) {
    AudioDeviceID id=currentInput();
    return id && id==findByUID(CFSTR("PhoneMic_UID"));
}
uint64_t pm_played(void){return atomic_load(&played);}
uint64_t pm_drops(void){return atomic_load(&drops);}
uint64_t pm_underruns(void){return atomic_load(&underruns);}
void pm_reset(void){atomic_store(&flushAt,atomic_load(&writeAt));}
void pm_write(const void *data, int n){
    const int16_t *samples=data;
    uint64_t w=atomic_load(&writeAt), r=atomic_load(&readAt);
    if(n<=0 || (uint64_t)n>CAPACITY || w-r+n>CAPACITY){atomic_fetch_add(&drops,1);return;}
    for(int i=0;i<n;i++)ring[(w+i)&(CAPACITY-1)]=samples[i]*(1.0f/32768);
    atomic_store(&writeAt,w+n);
}
static OSStatus render(AudioDeviceID id,const AudioTimeStamp *now,const AudioBufferList *in,
                       const AudioTimeStamp *inTime,AudioBufferList *out,const AudioTimeStamp *outTime,void *ctx){
    if(!out || !out->mNumberBuffers) return noErr;
    UInt32 frames=UINT32_MAX;
    for(UInt32 k=0;k<out->mNumberBuffers;k++){
        AudioBuffer b=out->mBuffers[k];
        if(!b.mData || !b.mNumberChannels)continue;
        memset(b.mData,0,b.mDataByteSize);
        UInt32 count=b.mDataByteSize/(b.mNumberChannels*sizeof(float));
        if(count<frames)frames=count;
    }
    if(frames==UINT32_MAX || !frames)return noErr;
    uint64_t r=atomic_load(&readAt), f=atomic_load(&flushAt), w=atomic_load(&writeAt);
    if(r<f){r=f;primed=false;atomic_store(&readAt,r);}
    uint64_t available=w-r;
    if(!primed && available<(frames>TARGET?frames:TARGET))return noErr;
    primed=true;
    if(available>HIGH && frames<=TARGET) {
        r=w-TARGET;available=TARGET;atomic_fetch_add(&drops,1);
    }
    UInt32 count=available<frames?(UInt32)available:frames;
    for(UInt32 k=0;k<out->mNumberBuffers;k++){
        AudioBuffer b=out->mBuffers[k];
        if(!b.mData)continue;
        float *dst=(float *)b.mData;
        for(UInt32 i=0;i<count;i++){
            float v=ring[(r+i)&(CAPACITY-1)];
            for(UInt32 c=0;c<b.mNumberChannels;c++) *dst++=v;
        }
    }
    atomic_store(&readAt,r+count);
    atomic_fetch_add(&played,count);
    if(count<frames){primed=false;atomic_fetch_add(&underruns,1);}
    return noErr;
}
void pm_close(void){
    if(previous && currentInput()==microphone)
        AudioObjectSetPropertyData(kAudioObjectSystemObject,&inputAddress,0,NULL,sizeof(previous),&previous);
    previous=0;
    if(callback){
        AudioDeviceStop(output,callback);
        AudioDeviceDestroyIOProcID(output,callback);
        callback=NULL;
    }
    microphone=output=0;
    memset(ring,0,sizeof(ring));
}
int pm_open(int select_input){
    pm_close();
    atomic_store(&readAt,0);atomic_store(&writeAt,0);atomic_store(&flushAt,0);
    atomic_store(&played,0);atomic_store(&drops,0);atomic_store(&underruns,0);primed=false;
    microphone=findByUID(CFSTR("PhoneMic_UID"));output=findByUID(CFSTR("PhoneMic_2_UID"));
    if(!microphone || !output)return -1;
    AudioObjectPropertyAddress key={kAudioDevicePropertyStreamFormat,kAudioDevicePropertyScopeOutput,0};
    AudioStreamBasicDescription fmt={0};
    UInt32 size=sizeof(fmt);
    if(AudioObjectGetPropertyData(output,&key,0,NULL,&size,&fmt) || fmt.mSampleRate!=48000 ||
        fmt.mFormatID!=kAudioFormatLinearPCM || !(fmt.mFormatFlags&kAudioFormatFlagIsFloat) ||
        fmt.mBitsPerChannel!=32 || fmt.mChannelsPerFrame!=2)return -2;
    OSStatus status=AudioDeviceCreateIOProcID(output,render,NULL,&callback);
    if(!status)status=AudioDeviceStart(output,callback);
    if(status){pm_close();return status;}
    if(select_input){
        AudioDeviceID old=currentInput();
        if(old!=microphone && !AudioObjectSetPropertyData(kAudioObjectSystemObject,&inputAddress,0,NULL,sizeof(microphone),&microphone))
            previous=old;
    }
    return 0;
}
