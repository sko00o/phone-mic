// Exercise the actual bundle in a process-local mock HAL without installing it or accessing any microphone.
#include <CoreAudio/AudioServerPlugIn.h>
#include <assert.h>
#include <dlfcn.h>
#include <stdio.h>
#include <math.h>
#include <string.h>
static AudioServerPlugInDriverRef d;
static OSStatus storage(AudioServerPlugInHostRef h,CFStringRef key,CFPropertyListRef *v){*v=NULL;return 0;}
static int readprop(AudioObjectID id,UInt32 key,UInt32 scope,void *val,int n) {
  AudioObjectPropertyAddress a={key,scope,0};
  UInt32 size=0;assert((*d)->GetPropertyDataSize(d,id,0,&a,0,NULL,&size)==0);
  assert(size<=n);
  UInt32 actual=0;
  assert((*d)->GetPropertyData(d,id,0,&a,0,NULL,n,&actual,val)==0);
  assert(size==actual);
  return actual;
}
int main(int argc,char **argv) {
  assert(argc==2);
  void *h=dlopen(argv[1],RTLD_NOW);
  if(!h){puts(dlerror());return 1;}
  void *(*factory)(CFAllocatorRef,CFUUIDRef)=dlsym(h,"BlackHole_Create");
  assert(factory);
  d=factory(NULL,kAudioServerPlugInTypeUUID);
  AudioServerPlugInHostInterface host={.CopyFromStorage=storage};
  assert(d && (*d)->Initialize(d,&host)==0);
  UInt32 global=kAudioObjectPropertyScopeGlobal, input=kAudioObjectPropertyScopeInput,output=kAudioObjectPropertyScopeOutput;
  AudioObjectID devices[2]={},streams[2]={};
  assert(readprop(kAudioObjectPlugInObject,kAudioPlugInPropertyDeviceList,global,devices,sizeof(devices))==sizeof(devices));
  for(int i=0;i<2;i++){
    CFStringRef uid=NULL;
    UInt32 x=0;
    readprop(devices[i],kAudioDevicePropertyDeviceUID,global,&uid,sizeof(uid));
    assert(CFEqual(uid,i ? CFSTR("PhoneMic_2_UID") : CFSTR("PhoneMic_UID")));
    AudioObjectPropertyAddress lookup={kAudioPlugInPropertyTranslateUIDToDevice,global,0};
    UInt32 actual=0;
    assert((*d)->GetPropertyData(d,1,0,&lookup,sizeof(uid),&uid,sizeof(x),&actual,&x)==0 && x==devices[i]);
    CFRelease(uid);
    readprop(devices[i],kAudioDevicePropertyIsHidden,global,&x,4);assert(x==i);
    readprop(devices[i],kAudioDevicePropertyDeviceCanBeDefaultDevice,i?output:input,&x,4);assert(x==!i);
    assert(readprop(devices[i],kAudioDevicePropertyStreams,i?input:output,&x,4)==0);
    assert(readprop(devices[i],kAudioDevicePropertyStreams,i?output:input,&streams[i],4)==4);
    readprop(streams[i],kAudioObjectPropertyOwner,global,&x,4);assert(x==devices[i]);
    AudioStreamBasicDescription fmt;
    readprop(streams[i],kAudioStreamPropertyVirtualFormat,global,&fmt,sizeof(fmt));
    assert(fmt.mSampleRate==48000 && fmt.mChannelsPerFrame==2 && fmt.mBytesPerFrame==8);
    assert((*d)->StartIO(d,devices[i],17)==0);
  }
  enum { frames=480 };
  float source[2*frames],dest[2*frames];
  AudioServerPlugInIOCycleInfo info={0};
  for(int j=0;j<500;j++){
    info.mCurrentTime.mSampleTime=info.mInputTime.mSampleTime=info.mOutputTime.mSampleTime=j*frames;
    for(int i=0;i<2*frames;i++)source[i]=0.4*sin((j*frames+i/2)*440.0*2*M_PI/48000);
    assert(!(*d)->DoIOOperation(d,devices[1],streams[1],17,kAudioServerPlugInIOOperationWriteMix,frames,&info,source,NULL));
    assert(!(*d)->DoIOOperation(d,devices[0],streams[0],17,kAudioServerPlugInIOOperationReadInput,frames,&info,dest,NULL));
    assert(!memcmp(source,dest,sizeof(dest)));
  }
  info.mInputTime.mSampleTime+=frames;
  assert(!(*d)->DoIOOperation(d,devices[0],streams[0],17,kAudioServerPlugInIOOperationReadInput,frames,&info,dest,NULL));
  for(int i=0;i<2*frames;i++)assert(dest[i]==0.0f);
  for(int i=0;i<2;i++) assert(!(*d)->StopIO(d,devices[i],17));
  puts("PASS: UID, visibility, stream scope, default eligibility, 240000 frames identical and stale audio silenced.");
}
