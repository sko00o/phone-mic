"""Exercise the installed user service from the native panel when no clients are using it."""
from pathlib import Path
import sys,ssl,time,urllib.parse,subprocess,http.client,json
sys.path.insert(0,str(Path.home()/'.local/lib/phone-mic'))
import panel
def wait_for(test):
    for _ in range(60):
        loop=panel.GLib.MainLoop()
        panel.GLib.timeout_add(100,lambda:(loop.quit(),False)[1]);loop.run()
        if test():return
    raise RuntimeError("State did not settle")
def sources():
    return [item['info']['props'].get('node.name') for item in json.loads(subprocess.check_output(["pw-dump"])) if item.get('type')=='PipeWire:Interface:Node' and item['info']['props'].get('media.class')=='Audio/Source']
def output():
    return next(x for x in subprocess.check_output(['wpctl','inspect','@DEFAULT_AUDIO_SINK@'],text=True).splitlines() if 'node.name' in x)
def key(v):return v['Link'].split('#')[-1]
a=panel.read('pair')
assert not a['Active'] and not a['Reading'] and a['Driver'] and a['Default']
assert sources().count('phone_mic')==1
oldout=output()
host=urllib.parse.urlparse(a['Address'])
ctx=ssl.SSLContext(ssl.PROTOCOL_TLS_CLIENT)
ctx.load_verify_locations(cadata=Path(a['CertPath']).read_bytes())
def code(method,path,token='',origin=None):
    c=http.client.HTTPSConnection(host.hostname,host.port,context=ctx,timeout=3)
    try:
        c.request(method,path,b'',{'X-Phone-Key':token,'Origin':origin or a['Address'].rstrip('/')})
        resp=c.getresponse()
        resp.read()
        return resp.status
    finally:c.close()
assert code("GET","/")==200
for path in ['/status','/pair-json','/control.sock','/identity.pem','/phone-mic','/qr','/certificate']:
    assert code('GET',path)==404
assert code("POST","/pair",key(a),'https://invalid.example')==403
assert code("POST","/pair",key(a))==200
print("PASS: certificate, handset endpoint and private control isolation")
win=panel.Gtk.OffscreenWindow()
ctrl=panel.Panel(win)
ctrl.tick()
win.show_all()
ctrl.change.clicked()
b=panel.read('pair')
assert key(a)!=key(b) and key(b)==key(ctrl.last)
assert code('POST','/pair',key(a))==401 and code('POST','/pair',key(b))==200
print('PASS: native re-pair button invalidates prior QR')
def updated():
    if ctrl.busy:return False
    ctrl.tick()
    return ctrl.current and ctrl.current['Driver'] and ctrl.current['Default']
try:
    assert not b['Active'] and not b['Reading']
    ctrl.power.clicked()
    wait_for(lambda:not ctrl.busy and ctrl.current is None)
    wait_for(lambda:'phone_mic' not in sources())
    assert output()==oldout
    print('PASS: stop removes the input and preserves the speaker')
    ctrl.power.clicked()
    wait_for(updated)
    d=panel.read('pair')
    assert key(b)!=key(d) and d['Root']==a['Root'] and d['Leaf']==a['Leaf']
    assert code('POST','/pair',key(b))==401 and code('POST','/pair',key(d))==200
    assert sources().count('phone_mic')==1 and output()==oldout
    print('PASS: restart, fresh QR, persistent certificate, default input, unchanged speaker')
finally:
    subprocess.check_call(['systemctl','--user','start','phone-mic.service'])
    win.destroy()
