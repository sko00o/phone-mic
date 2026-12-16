/* Native PipeWire source. A private SOCK_SEQPACKET socket on fd 3 is the only
 * data path. A node never connects to an amplifier or captures an input device.
 * No RT_PROCESS flag: the socket and all stream callbacks run on the same loop.
 */
#include <pipewire/pipewire.h>
#include <spa/param/audio/format-utils.h>
#include <sys/socket.h>
#include <signal.h>
#include <errno.h>
#include <time.h>
#include <unistd.h>
#include <inttypes.h>
#include <string.h>
#include <stdio.h>
#include <stdlib.h>

enum { RATE = 48000, PACKET = 1920, CAP = 16384, START = 2880, HIGH = 7680 };
struct source {
    struct pw_main_loop *main;
    struct pw_stream *stream;
    int fd;
    enum pw_stream_state state;
    int16_t fifo[CAP];
    unsigned pos, count;
    bool primed, stopping;
    uint64_t accepted, played, lost, generation, last_ns;
};

static uint64_t mono_ns(void) {
    struct timespec now;
    clock_gettime(CLOCK_MONOTONIC, &now);
    return ((uint64_t)now.tv_sec*1000000000u)+now.tv_nsec;
}
static void reset_queue(struct source *s) {
    s->pos = s->count = 0;
    s->primed = false;
    s->last_ns = 0;
    memset(s->fifo, 0, sizeof(s->fifo));
}
static void report(void *data, uint64_t expirations) {
    (void)expirations;
    struct source *s = data;
    if (!s->stream || s->state < PW_STREAM_STATE_PAUSED) return;
    char msg[164];
    int n = snprintf(msg, sizeof(msg), "%u %d %" PRIu64 " %" PRIu64 " %" PRIu64 " %" PRIu64,
        pw_stream_get_node_id(s->stream), s->state == PW_STREAM_STATE_STREAMING,
        s->generation, s->accepted, s->played, s->lost);
    if (n<=0 || (size_t)n>=sizeof(msg)) return;
    if (send(s->fd, msg, n, MSG_DONTWAIT|MSG_NOSIGNAL)<0 &&
            errno != EAGAIN && errno != EINTR) pw_main_loop_quit(s->main);
}
static void changed(void *data, enum pw_stream_state old, enum pw_stream_state state, const char *reason) {
    struct source *s=data;
    s->state = state;
    reset_queue(s);
    if (s->stopping) return;
    if (state==PW_STREAM_STATE_ERROR || (state==PW_STREAM_STATE_UNCONNECTED && old>=PW_STREAM_STATE_CONNECTING)) {
        fprintf(stderr,"Phone Mic: PipeWire disconnected (%s)\n", reason ? reason:"closed");
        pw_main_loop_quit(s->main);
    }
    report(s,0);
}
static void enqueue(struct source *s, const uint8_t *block) {
    s->accepted+=PACKET;
    // Discard input while nobody is recording. A future reader must never
    // receive a conversation that happened before it opened the microphone.
    if (s->state != PW_STREAM_STATE_STREAMING) return;
    uint64_t now=mono_ns();
    if (s->last_ns && now - s->last_ns > 240000000u) reset_queue(s);
    s->last_ns=now;
    if (s->count+PACKET>HIGH) {
        unsigned discard=s->count-PACKET;
        s->lost+=discard;
        s->pos=(s->pos+discard)%CAP;
        s->count-=discard;
    }
    unsigned off=(s->pos+s->count)%CAP, n=SPA_MIN(PACKET,CAP-off);
    memcpy(s->fifo+off,block,n*2);
    if(n<PACKET)memcpy(s->fifo,block+2*n,(PACKET-n)*2);
    s->count+=PACKET;
}
static void incoming(void *data, int fd, uint32_t mask) {
    struct source *s=data;
    if (mask & (SPA_IO_HUP | SPA_IO_ERR)) {pw_main_loop_quit(s->main);return;}
    for(unsigned i=0;i<16;i++){
        uint8_t buf[2*PACKET+1];
        ssize_t n=recv(fd,buf,sizeof(buf),MSG_DONTWAIT|MSG_TRUNC);
        if(n<0 && (errno==EAGAIN||errno==EINTR))return;
        if(n<=0){pw_main_loop_quit(s->main);return;}
        if(n==9 && buf[0]=='R'){
            uint64_t epoch;
            memcpy(&epoch,buf+1,8);
            if (s->generation!=epoch) {
                s->generation=epoch;
                s->played=s->accepted=s->lost=0;
            }
            reset_queue(s);
            report(s,0);
        }else if(n==2*PACKET+1 && buf[0]=='A'){
            enqueue(s,buf+1);
        }
    }
}
static void render(void *data) {
    struct source *s=data;
    struct pw_buffer *p=pw_stream_dequeue_buffer(s->stream);
    if(!p)return;
    struct spa_data *d=&p->buffer->datas[0];
    if (!d->data || !d->chunk) {pw_stream_queue_buffer(s->stream,p); return;}
    uint32_t frames = d->maxsize/2;
    if (p->requested>0 && p->requested<frames) frames=(uint32_t)p->requested;
    int16_t *dst=d->data;
    memset(dst,0,frames*2);
    if(s->count && mono_ns()-s->last_ns>240000000u)reset_queue(s);
    if(s->count>=START)s->primed=true;
    if(s->primed) {
        unsigned n=SPA_MIN(frames,s->count),a=SPA_MIN(n,CAP-s->pos);
        memcpy(dst,s->fifo+s->pos,a*2);
        if(a<n)memcpy(dst+a,s->fifo,(n-a)*2);
        s->played+=n;
        s->count-=n;
        s->pos=(s->pos+n)%CAP;
        if(n<frames)s->primed=false;
    }
    d->chunk->offset=0;d->chunk->size=frames*2;d->chunk->stride=2;
    p->size=frames;
    pw_stream_queue_buffer(s->stream,p);
}
static const struct pw_stream_events events={
    PW_VERSION_STREAM_EVENTS, .state_changed=changed, .process=render
};
static void quit_signal(void *data, int sig) {
    (void)sig;
    struct source *s=data;
    s->stopping=true;
    pw_main_loop_quit(s->main);
}
int main(int argc,char **argv) {
    struct source s={.fd=3};
    int type=0; socklen_t len=sizeof(type);
    if(getsockopt(s.fd,SOL_SOCKET,SO_TYPE,&type,&len)!=0||type!=SOCK_SEQPACKET) return 64;
    pw_init(&argc,&argv);
    s.main=pw_main_loop_new(NULL);
    if(!s.main)return 2;
    struct pw_loop *loop=pw_main_loop_get_loop(s.main);
    pw_loop_add_signal(loop,SIGTERM,quit_signal,&s);
    pw_loop_add_signal(loop,SIGINT,quit_signal,&s);
    if(!pw_loop_add_io(loop,s.fd,SPA_IO_IN|SPA_IO_HUP|SPA_IO_ERR,false,incoming,&s))return 3;
    struct spa_source *timer=pw_loop_add_timer(loop,report,&s);
    struct timespec period={0,150000000};
    if(!timer||pw_loop_update_timer(loop,timer,&period,&period,false)<0)return 4;
    struct pw_properties *props=pw_properties_new(
        PW_KEY_MEDIA_TYPE, "Audio", PW_KEY_MEDIA_CLASS, "Audio/Source",
        PW_KEY_MEDIA_ROLE, "Communication", PW_KEY_NODE_NAME, "phone_mic",
        PW_KEY_NODE_DESCRIPTION, "Phone Mic", PW_KEY_MEDIA_NAME, "Phone Mic",
        PW_KEY_NODE_VIRTUAL, "true", PW_KEY_NODE_WANT_DRIVER, "true",
        PW_KEY_NODE_PAUSE_ON_IDLE, "true", PW_KEY_NODE_LATENCY, "480/48000",
        PW_KEY_PRIORITY_SESSION, "1250", PW_KEY_AUDIO_CHANNELS, "1",
        "audio.position", "[ MONO ]", "node.autoconnect", "false", NULL);
    s.stream=pw_stream_new_simple(loop,"Phone Mic",props,&events,&s);
    if(!s.stream)return 5;
    uint8_t mem[1024];
    struct spa_pod_builder b=SPA_POD_BUILDER_INIT(mem,sizeof(mem));
    struct spa_audio_info_raw info={
        .format=SPA_AUDIO_FORMAT_S16_LE,.rate=RATE,.channels=1,.position={SPA_AUDIO_CHANNEL_MONO}
    };
    const struct spa_pod *params[]={spa_format_audio_raw_build(&b,SPA_PARAM_EnumFormat,&info)};
    int err=pw_stream_connect(s.stream,PW_DIRECTION_OUTPUT,PW_ID_ANY,PW_STREAM_FLAG_MAP_BUFFERS,params,1);
    if(err<0){fprintf(stderr,"PipeWire connect failed: %s\n",strerror(-err));return 6;}
    pw_main_loop_run(s.main);
    bool requested=s.stopping;
    s.stopping=true;
    pw_stream_destroy(s.stream);
    pw_main_loop_destroy(s.main);
    pw_deinit();
    return requested?0:7;
}
