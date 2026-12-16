// Only for isolated integration tests. Model the macOS HAL broker, using
// the receiver's actual C code and driver binary. Never touches host audio.
#include <CoreAudio/CoreAudio.h>
#include <CoreAudio/AudioServerPlugIn.h>
#include <assert.h>
#include <dlfcn.h>
#include <stdlib.h>
#include <stdio.h>
#include <string.h>

static AudioServerPlugInDriverRef plugin;
static AudioObjectID devices[2], streams[2], selected=97;
static AudioServerPlugInHostInterface host;
static AudioDeviceIOProc proc;
static int cycles;
static OSStatus emptyStorage(AudioServerPlugInHostRef h,CFStringRef key,CFPropertyListRef *v){*v=NULL;return 0;}
static OSStatus get(AudioObjectID id, const AudioObjectPropertyAddress *a,UInt32 q,const void *qual,UInt32 *size,void *out){
    UInt32 bytes=*size;
    return (*plugin)->GetPropertyData(plugin,id,0,a,q,qual,bytes,size,out);
}
static void loadDriver(void){
    if(plugin)return;
    void *h=dlopen(getenv("TEST_DRIVER_BINARY"),RTLD_NOW);
    assert(h);
    void *(*factory)(CFAllocatorRef,CFUUIDRef)=dlsym(h,"BlackHole_Create");
    assert(factory);
    plugin=factory(NULL,kAudioServerPlugInTypeUUID);
    host.CopyFromStorage=emptyStorage;
    assert(plugin && !(*plugin)->Initialize(plugin,&host));
    AudioObjectPropertyAddress a={kAudioPlugInPropertyDeviceList,kAudioObjectPropertyScopeGlobal,0};
    UInt32 n=sizeof(devices);
    assert(!get(kAudioObjectPlugInObject,&a,0,NULL,&n,devices) && n==sizeof(devices));
    a.mSelector=kAudioDevicePropertyStreams;
    for(int i=0;i<2;i++){
        n=4;
        assert(!get(devices[i],&a,0,NULL,&n,&streams[i]) && n==4);
    }
}
static OSStatus testGet(AudioObjectID id,const AudioObjectPropertyAddress *a,UInt32 q,const void *qual,UInt32 *size,void *out){
    loadDriver();
    AudioObjectPropertyAddress k=*a;
    if(k.mSelector==kAudioHardwarePropertyDefaultInputDevice){*(UInt32 *)out=selected;return noErr;}
    if(k.mSelector==kAudioHardwarePropertyTranslateUIDToDevice){
        k.mSelector=kAudioPlugInPropertyTranslateUIDToDevice;
        return get(kAudioObjectPlugInObject,&k,q,qual,size,out);
    }
    if(k.mSelector==kAudioDevicePropertyStreamFormat){
        assert(id==devices[1]);
        k.mSelector=kAudioStreamPropertyVirtualFormat;k.mScope=kAudioObjectPropertyScopeGlobal;id=streams[1];
    }
    return get(id,&k,q,qual,size,out);
}
static OSStatus testSet(AudioObjectID id,const AudioObjectPropertyAddress *a,UInt32 q,const void *qual,UInt32 n,const void *v){
    assert(a->mSelector==kAudioHardwarePropertyDefaultInputDevice && n==4);
    selected=*(const UInt32*)v;
    assert(selected==devices[0] || selected==97);return noErr;
}
static OSStatus testCreate(AudioDeviceID id,AudioDeviceIOProc fn,void *u,AudioDeviceIOProcID *out){
    assert(id==devices[1]);proc=fn;*out=fn;return noErr;
}
static OSStatus testStart(AudioDeviceID id,AudioDeviceIOProcID fn){
    assert(id==devices[1]);cycles=0;
    for(int i=0;i<2;i++)assert(!(*plugin)->StartIO(plugin,devices[i],17));
    return noErr;
}
static OSStatus testStop(AudioDeviceID id,AudioDeviceIOProcID fn){
    assert(selected==97);
    for(int i=0;i<2;i++)assert(!(*plugin)->StopIO(plugin,devices[i],17));
    proc=NULL;return noErr;
}
#define AudioObjectGetPropertyData testGet
#define AudioObjectSetPropertyData testSet
#define AudioDeviceCreateIOProcID testCreate
#define AudioDeviceStart testStart
#define AudioDeviceStop testStop
#define AudioDeviceDestroyIOProcID(id,fn) ((void)0)
#define pm_write pushOnly
#include "../audio_darwin.c"
#undef pm_write

void pm_write(const void *data,int n){
    assert(n==1920 && proc && selected==devices[0]);
    pushOnly(data,n);
    enum {N=480};
    float source[2*N], result[2*N];
    AudioBufferList buffer={1,{{2,sizeof(source),source}}};
    for(int i=0;i<n/N;i++){
        AudioServerPlugInIOCycleInfo info={0};
        info.mCurrentTime.mSampleTime=info.mInputTime.mSampleTime=info.mOutputTime.mSampleTime=cycles++ * N;
        AudioBufferList noInput={0};
        assert(!proc(devices[1],&info.mCurrentTime,&noInput,&info.mInputTime,&buffer,&info.mOutputTime,NULL));
        assert(!(*plugin)->DoIOOperation(plugin,devices[1],streams[1],17,kAudioServerPlugInIOOperationWriteMix,N,&info,source,NULL));
        assert(!(*plugin)->DoIOOperation(plugin,devices[0],streams[0],17,kAudioServerPlugInIOOperationReadInput,N,&info,result,NULL));
        assert(!memcmp(source,result,sizeof(result)));
    }
}
