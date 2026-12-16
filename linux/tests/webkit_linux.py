"""Ephemeral WebKitGTK, generated test signal, private X server. No real microphone or saved audio."""
from pathlib import Path
import gi, os, json, ssl, hashlib, subprocess, sys, threading, time, urllib.parse
gi.require_version('Gtk','3.0')
gi.require_version('WebKit2','4.1')
from gi.repository import WebKit2,Gtk,GLib
cli=str(Path.home()/'.local/bin/phone-mic')
def state(cmd='json'):
    return json.loads(subprocess.check_output([cli,cmd]))
info=state('pair-json')
assert not info['Active'] and not info['Reading'] and info['Driver'] and info['Default']
host=urllib.parse.urlparse(info['Address']).hostname
ctx=WebKit2.WebContext.new_ephemeral()
wv=WebKit2.WebView.new_with_context(ctx)
settings=wv.get_settings()
settings.set_enable_webaudio(True)
settings.set_media_playback_requires_user_gesture(False)
window=Gtk.Window()
window.set_default_size(390,844)
window.add(wv)
test={'success':False,'phase':'loading','start':time.monotonic(),'loaded':False,'allowed':False}
samples=[]
def on_tls(view,uri,cert,errors):
    raw=ssl.PEM_cert_to_DER_cert(cert.get_property('certificate-pem'))
    if test['allowed'] or hashlib.sha256(raw).hexdigest().upper()!=info['Leaf'] or urllib.parse.urlparse(uri).hostname!=host:
        print('Unexpected TLS peer');Gtk.main_quit();return True
    ctx.allow_tls_certificate_for_host(cert,host)
    test['allowed']=True
    GLib.idle_add(lambda: (view.load_uri(info['Address']),False)[1])
    return True
wv.connect('load-failed-with-tls-errors',on_tls)
wv.connect('permission-request',lambda _,permission:(permission.deny(),True)[1])
def js(script):
    def finish(w,t,*args):
        try:
            val=w.evaluate_javascript_finish(t)
            if val and val.is_string():
                print('client',val.to_string()[:142])
        except Exception as err: print('JS error',type(err).__name__);Gtk.main_quit()
    wv.evaluate_javascript(script,-1,None,None,None,finish,None)
prefix="""
(() => {
 if (!document.querySelector('#pin')) return;
 const pins=[];
 Object.defineProperty(navigator,'mediaDevices',{value:{getUserMedia: async()=>{
    const ctx=new AudioContext({sampleRate:48000}),osc=ctx.createOscillator(),gain=ctx.createGain(),out=ctx.createMediaStreamDestination();
    osc.frequency.value=750;gain.gain.value=.25;osc.connect(gain);gain.connect(out);osc.start();await ctx.resume();pins.push(ctx,osc,gain,out);return out.stream;
 }}});
 document.querySelector('#pin').value=PIN_HERE;
 document.querySelector('form button').click();
 return 'manual PIN / WebKitGTK';
})()
"""
def loaded(view,event):
    if event!=WebKit2.LoadEvent.FINISHED or test['loaded'] or view.get_uri()!=info['Address']:return
    if not test['allowed'] and not view.get_tls_info()[0]:return
    if not view.get_tls_info()[0]:return
    test['loaded']=True
    test['phase']='pair'
    js(prefix.replace('PIN_HERE',json.dumps(info['PIN'])))
wv.connect("load-changed",loaded)
def signal_ok(start,need):
    return len([1 for a,h in samples[start:] if a>3900 and abs(h-750)<=12])>=need
def silent(start):
    return len(samples)>start+6 and all(x[0]<15 for x in samples[-4:])
def diagnostic():
    js("[document.title, document.visibilityState, document.querySelector('#pill')?.textContent,document.querySelector('#error')?.textContent].join(' / ')")
    GLib.timeout_add(250,lambda:(Gtk.main_quit(),False)[1])
def tick():
    if time.monotonic()-test['start']>18:
        print('timeout',test['phase'],samples[-9:]);diagnostic();return False
    phase=test['phase']
    if phase=='pair' and len(samples)>=5 and time.monotonic()-test['start']>1.3:
        assert all(x[0]<15 for x in samples)
        test['phase']='live'
        js("document.querySelector('#mic').click()")
    elif phase=='live' and signal_ok(0,10):
        v=state()
        if not v['Active'] or not v['Reading'] or v['Played']<23000:return True
        print('active frames=%d played=%d dropped=%d'%(v['Frames'],v['Played'],v['Dropped']))
        js("document.querySelector('#mic').click()");test.update(phase='mute',at=len(samples))
    elif phase=='mute' and silent(test['at']) and state()['Muted']:
        js("document.querySelector('#mic').click()");test.update(phase='resume',at=len(samples))
    elif phase=='resume' and signal_ok(test['at'],6):
        js("document.querySelector('#stop').click()");test.update(phase='stop',at=len(samples))
    elif phase=='stop' and silent(test['at']) and not state()['Active']:
        print('WebKitGTK / 750 Hz / pw-record PASS: PIN, active, mute, resume, stop')
        test['success']=True;Gtk.main_quit();return False
    return True
reader=subprocess.Popen(['python3','-u','tests/measure.py','pipewire'],stdout=subprocess.PIPE,text=True)
def read():
    for line in reader.stdout:samples.append(tuple(map(int,line.split())))
threading.Thread(target=read,daemon=True).start()
try:
    window.show_all()
    wv.load_uri(info['Address'])
    GLib.timeout_add(120,tick)
    Gtk.main()
finally:
    window.destroy()
    reader.stdout.close() if reader.poll() is not None else None
    if reader.poll() is None: reader.terminate();reader.wait(timeout=3)
if not test['success']:sys.exit(1)
