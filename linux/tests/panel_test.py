"""Offscreen native panel rendering outside the user's desktop; preview uses a test-only QR & PIN."""
import sys,os,subprocess,base64,hashlib,json
from pathlib import Path
sys.path.insert(0,str(Path.home()/'.local/lib/phone-mic'))
import panel
en = len(sys.argv)>1 and sys.argv[1]=="en"
panel._language = "en_US" if en else "zh_CN"
gtk=panel.Gtk
v=panel.read("pair")
assert v['Driver'] and v['Default'] and v['Address'].startswith("https://")
assert v['PIN'].isdecimal() and len(v['PIN'])==8 and v['Link'].split('#')[0]==v['Address']
win=gtk.OffscreenWindow()
ctrl=panel.Panel(win)
ctrl.tick()
win.show_all()
def drain():
    eventloop=panel.GLib.MainLoop()
    panel.GLib.timeout_add(120,lambda:(eventloop.quit(),False)[1])
    eventloop.run()
    while gtk.events_pending():gtk.main_iteration()
drain()
assert ctrl.qr.get_pixbuf() is not None
assert ctrl.pin.get_text().replace(' ','')==v['PIN']
assert ctrl.address.get_text()==v['Address']
assert ctrl.power.get_label()==('Stop receiving' if en else '停止接收')
assert ctrl.change.get_sensitive() and ctrl.cert.get_sensitive()
print("Panel live service PASS",win.get_size(),ctrl.state.get_text(),ctrl.device.get_text())
locale="en" if en else "zh"
v.update(Address="https://192.0.2.8:47831/",Link="https://example.invalid/#demo",QR=base64.b64encode(Path('tests/demo.png').read_bytes()).decode(),
         PIN="01234567",Active=False,Reading=False,Muted=False,Level=0)
panel.read=lambda cmd:v
ctrl.last=None
ctrl.tick();drain()
win.get_pixbuf().savev(f'tests/panel-{locale}-idle.png','png',[],[])
v.update(Active=True,Reading=True,Level=.125,Frames=48000)
ctrl.tick();drain()
assert ctrl.change.get_label()==('Disconnect and reset' if en else '断开并换码')
assert ctrl.bar.get_value()==36 and ctrl.change.get_style_context().has_class("disconnect")
win.get_pixbuf().savev(f'tests/panel-{locale}-live.png','png',[],[])
v.update(Muted=True)
ctrl.tick();drain()
assert ctrl.bar.get_value()==0 and ctrl.state.get_text()==('Phone muted' if en else '手机已静音')
assert ctrl.badge.get_style_context().has_class("warning")
def unavailable(cmd): raise OSError('test')
panel.read=unavailable
ctrl.tick();drain()
assert not ctrl.change.get_sensitive() and ctrl.qr.get_pixbuf() is None
assert ctrl.power.get_label()==('Start receiving' if en else '开始接收')
assert ctrl.power.get_name()=="main" and ctrl.bar.get_value()==0
assert not ctrl.change.get_style_context().has_class("disconnect")
assert ctrl.qr.get_style_context().has_class("offline")
win.destroy()
print('PASS: live panel, simulated active/muted/unavailable transitions')
