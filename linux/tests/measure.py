"""For a synthetic-input test only. Never save PCM or select a hardware device."""
import signal, array, json, math, os, subprocess, sys
from pathlib import Path
def check():
    return json.loads(subprocess.check_output([str(Path.home()/'.local/bin/phone-mic'),'json']))
s=check()
if not s['Driver'] or s['Active'] or s['Reading'] or not s['Default']:
    sys.exit('Virtual device in use or not the default. Stopping the synthetic test.')
if sys.argv[1]=='pulse':
    cmd=['ffmpeg','-nostdin','-loglevel','error','-f','pulse','-sample_rate','48000','-channels','1','-fragment_size','3840','-i','phone_mic','-ac','1','-ar','48000','-f','s16le','-']
else:
    cmd=['pw-record','--target=phone_mic','--properties={ node.dont-reconnect=true node.dont-fallback=true }','--rate=48000','--channels=1','--format=s16','-']
p=subprocess.Popen(cmd,stdin=subprocess.DEVNULL,stdout=subprocess.PIPE)
def interrupted(*args):raise SystemExit(1)
signal.signal(signal.SIGTERM,interrupted)
try:
    for i in range(210):
        x=array.array('h')
        b=p.stdout.read(9600)
        if len(b)<9600:break
        x.frombytes(b)
        rms=round(math.sqrt(sum(v*v for v in x)/len(x)))
        hz=10*sum(1 for j in range(1,len(x)) if x[j-1]<=0<x[j])
        print(rms,hz,flush=True)
except BrokenPipeError:pass
finally:
    p.terminate()
    try:p.wait(timeout=1.5)
    except subprocess.TimeoutExpired:p.kill();p.wait()
