#include "../audio_darwin.c"
#include <assert.h>
#include <stdio.h>
static float a[960];
static void pull(void){
    AudioBufferList b={1,{{2,sizeof(a),a}}};
    render(0,NULL,NULL,NULL,&b,NULL,NULL);
}
int main(void) {
    int16_t p[960];
    for(int i=0;i<960;i++)p[i]=i*30;
    pm_write(p,960);pull();assert(pm_played()==0);
    pm_write(p,960);pm_write(p,960);
    for(int i=0;i<10000;i++){
        for(int j=0;j<2;j++){
            pull();
            for(int k=0;k<480;k++)assert(a[k*2]==a[k*2+1] && a[k*2]==p[j*480+k]/32768.f);
        }
        pm_write(p,960);
    }
    assert(pm_played()==9600000 && !pm_drops() && !pm_underruns());
    pm_reset();pull();for(int i=0;i<960;i++)assert(a[i]==0);
    for(int i=0;i<15;i++)pm_write(p,960);
    pull();assert(pm_drops()==1);
    for(int i=0;i<6;i++)pull();
    assert(pm_underruns()==1);pm_close();
    puts("PASS: bounded buffer, channel duplication, 200 seconds, overflow and silence.");
}
