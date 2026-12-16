"""Run next to native/phone-mic-source. Captures only the test virtual source."""
import os,socket,subprocess,sys,time,struct,math,array,signal,select,statistics
source, test = socket.socketpair(socket.AF_UNIX,socket.SOCK_SEQPACKET)
assert source.fileno()==3
child = subprocess.Popen(['./native/phone-mic-source'],pass_fds=(3,))
source.close()
def run(*args): return subprocess.run(args,capture_output=True,text=True,timeout=5).stdout
def get_state():
    test.setblocking(False);last=None
    while select.select([test],[],[],0)[0]:
        b=test.recv(300)
        if not b:
            raise RuntimeError("native child terminated "+str(child.poll()))
        last=list(map(int,b.split()))
    return last
try:
    time.sleep(0.7)
    print('registered', (state:=get_state()),flush=True)
    assert state is not None and state[0]<100000 and state[1]==0, 'Expect a new idle source'
    print('\n'.join(s for s in run('wpctl','status','-n').splitlines() if 'phone_mic' in s or 'alsa_output' in s))
    print('\n'.join(s for s in run('wpctl','inspect','@DEFAULT_AUDIO_SOURCE@').splitlines() if 'node.name' in s or 'media.class' in s))
    print('\n'.join(s for s in run('pw-link','-o').splitlines() if 'phone_mic' in s))
    test.send(b'R'+struct.pack('<Q',1))
    # No consumer attached: the following must never play after recording begins.
    tone=b'A'+array.array('h',(int(math.sin(i*2*math.pi*500/48000)*8500) for i in range(1920))).tobytes()
    for _ in range(8): test.send(tone);time.sleep(.04)
    print('idle',get_state(),flush=True)
    from threading import Thread
    data=[]
    recording=subprocess.Popen(['ffmpeg','-nostdin','-loglevel','error','-f','pulse','-sample_rate','48000','-channels','1','-i','phone_mic','-t','3.6','-ac','1','-ar','48000','-f','s16le','pipe:1'],stdout=subprocess.PIPE)
    thread=Thread(target=lambda:data.append(recording.stdout.read()),daemon=True);thread.start()
    try:
        time.sleep(.8)
        print('opened by pulse client',get_state(),flush=True)
        print('\n'.join(s for s in run('pw-link','-l').splitlines() if 'phone_mic' in s or 'ffmpeg' in s))
        begin=time.monotonic()
        for i in range(35):
            test.send(tone);time.sleep(max(0,begin+0.04*(i+1)-time.monotonic()))
        test.send(b'R'+struct.pack('<Q',1))
        time.sleep(.35)
        print('sent tone & reset',get_state(),flush=True)
        assert recording.wait(timeout=6)==0
        thread.join(2)
    finally:
        if recording.poll() is None:recording.terminate();recording.wait(timeout=4)
    values=array.array('h');values.frombytes(data[0])
    levels=[round(math.sqrt(sum(i*i for i in values[a:a+4800])/4800)) for a in range(0,len(values),4800)]
    print('virtual source RMS in 100 ms bins',levels,flush=True)
    assert max(levels[0:3])<=3 and max(levels[-4:])<=3 and sum(v>4200 for v in levels)>=9
    print('PASS, silence before capture, active input, mute clears backlog')
finally:
    if child.poll() is None:child.terminate()
    child.wait(timeout=4)
    test.close()
