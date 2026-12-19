#!/usr/bin/python3
"""Small per-user GTK panel. Pairing data is read from a private local socket."""
import base64
import json
import math
import os
import socket
import subprocess
from pathlib import Path

import gi
gi.require_version("Gtk", "3.0")
gi.require_version("Gdk", "3.0")
from gi.repository import Gdk, GdkPixbuf, Gio, GLib, Gtk

_language = next((os.getenv(k) for k in ("LANGUAGE","LC_ALL","LC_MESSAGES","LANG") if os.getenv(k)), "")
def ui(zh, en):
    return zh if _language.lower().startswith("zh") else en

HERE=Path(__file__).resolve().parent
SOCK=Path(os.getenv("XDG_RUNTIME_DIR", "/run/user/"+str(os.getuid())))/"phone-mic/control.sock"
STYLE=b"""
#phone { background-color:#0b2025; }
#phone label { color:#f2f9f7; font: 14px 'Noto Sans CJK SC',sans-serif; }
#phone #wave { background:#92f6cc; border-radius:2px; }
#phone #badge { background:#163839; border-radius:18px; padding:6px 14px; }
#phone #badge label { color:#92f6cc; font-size:13px; }
#phone #badge.warning { background:#3c332c; }
#phone #badge.warning label, #phone label.warning { color:#ffd19a; }
#phone label#brand { font-size:25px; font-weight:bold; }
#phone label#sub { font-size:13px; color:#afc8c5; }
#phone label#state { font-size:13px; color:#afc8c5; }
#phone label#state.warning { color:#ffd19a; }
#phone label#step { font-size:16px; font-weight: bold; }
#phone label#pin { font: bold 19px monospace; letter-spacing:1px; }
#phone label#addr { font: 13px monospace; color:#afc8c5; }
#phone #number { background:#1d403f; border-radius:15px; color:#92f3c9; font:bold 14px sans-serif; }
#phone #meterbox { background:#143136; border-radius:15px; padding:14px 17px; }
#phone #qr { background:white; padding:10px; border-radius:18px; }
#phone #qr.offline { background:#143136; }
#phone levelbar, #phone levelbar trough { background:none; border:0; padding:0; box-shadow:none; }
#phone levelbar block { background:#345055; border:none; border-radius:6px; min-width:3px; min-height:10px; margin:0 1px; box-shadow:none; }
#phone levelbar block.filled { background:#92f6cc; }
#phone levelbar block.filled:nth-last-child(-n+5) { background:#ffd19a; }
#phone button { background:#214347; border:none; border-radius:8px; box-shadow:none; text-shadow:none; padding:6px 12px; color:white; }
#phone button:hover { background:#31585a; }
#phone button:disabled { opacity:0.4; }
#phone button label { font-size:13px; }
#phone button#main { background:#92f6cc; }
#phone button#main label { color:#093830; font-weight:bold; }
#phone button#main:hover { background:#b0ffde; }
#phone button.disconnect { background:#393630; }
#phone button.disconnect label { color:#ffd19a; }
#phone button.disconnect:hover { background:#504335; }
"""

METER_BARS=52

def style(widget, name, enabled):
    context=widget.get_style_context()
    if enabled:context.add_class(name)
    else:context.remove_class(name)

def read(cmd):
    with socket.socket(socket.AF_UNIX,socket.SOCK_STREAM) as s:
        s.settimeout(.65)
        s.connect(str(SOCK))
        s.sendall((cmd+'\n').encode())
        with s.makefile('rb') as f:
            return json.load(f)

def box(vertical=False,space=10):
    return Gtk.Box(orientation=Gtk.Orientation.VERTICAL if vertical else Gtk.Orientation.HORIZONTAL,spacing=space)
def pack(parent,child,expand=False):
    parent.pack_start(child,expand,expand,0)
    return child
def label(parent,value="",name="sub",expand=False,align=0):
    x=Gtk.Label(label=value,xalign=align)
    x.set_name(name)
    return pack(parent,x,expand)
def button(parent,value,callback,primary=False):
    b=Gtk.Button(label=value)
    if primary:b.set_name("main")
    b.connect("clicked",callback)
    return pack(parent,b)

class Panel:
    def __init__(self,win):
        self.win=win
        win.set_title("Phone Mic")
        win.set_name("phone")
        win.set_icon_from_file(str(HERE/"phone-mic.png"))
        win.set_resizable(False)
        css=Gtk.CssProvider()
        css.load_from_data(STYLE)
        Gtk.StyleContext.add_provider_for_screen(Gdk.Screen.get_default(),css,Gtk.STYLE_PROVIDER_PRIORITY_APPLICATION)
        self.root=box(True,20);self.root.set_border_width(26)
        win.add(self.root)
        head=pack(self.root,box())
        mark=pack(head,box(False,3))
        for height in [9,20,32,20,9]:
            bar=pack(mark,box());bar.set_name("wave")
            bar.set_size_request(4,height);bar.set_valign(Gtk.Align.CENTER)
        label(head,"Phone Mic","brand")
        label(head,ui("虚拟麦克风", "Virtual microphone"),"sub",True).set_tooltip_text(socket.gethostname())
        self.badge=pack(head,box(False,8));self.badge.set_name("badge")
        self.badge.set_valign(Gtk.Align.CENTER)
        label(self.badge,"●","indicator")
        self.state=label(self.badge,ui("正在检查服务", "Checking receiver"),"connection")
        body=pack(self.root,box(False,28))
        left=pack(body,box(True,10))
        self.qr=pack(left,Gtk.Image());self.qr.set_size_request(220,220);self.qr.set_name('qr')
        line=pack(left,box(False,12)); label(line,ui("配对码", "PIN"),"sub",True,1)
        self.pin=label(line,"···· ····","pin",True)
        right=pack(body,box(True,15),True)
        right.set_valign(Gtk.Align.CENTER)
        for n,title,bodytext in [
          ("1",ui("用手机相机扫码", "Scan with your phone"),ui("连接同一局域网，在 Safari 或 Chrome 打开。", "Join the same LAN. Open in Safari or Chrome.")),
          ("2",ui("点击「开始传音」", "Tap “Start streaming”"),ui("允许手机访问麦克风，保持网页在前台。", "Allow the mic and keep the page visible.")),
          ("3",ui("在 Linux 应用中选择 Phone Mic", "Select Phone Mic in your app"),ui("允许应用收音，也可用系统默认输入。", "Allow your app to use the microphone."))]:
            row=pack(right,box(False,10))
            step=label(row,n,"number",False,.5);step.set_size_request(28,28);step.set_valign(Gtk.Align.START)
            t=pack(row,box(True,4))
            label(t,title,"step");label(t,bodytext)
        actions=pack(right,box())
        self.change=button(actions,ui("更换配对码", "Reset PIN"),self.rotate)
        self.cert=button(actions,ui("证书说明", "Certificates"),self.show_cert)
        mid=pack(self.root,box(True,12));mid.set_name("meterbox")
        status=pack(mid,box())
        label(status,ui("手机音量", "Phone level"),"sub",True)
        self.usage=label(status)
        self.device=label(status,"","state")
        self.bar=pack(mid,Gtk.LevelBar.new_for_interval(0,METER_BARS))
        self.bar.set_mode(Gtk.LevelBarMode.DISCRETE)
        self.bar.get_accessible().set_name(ui("手机音量", "Phone level"))
        foot=pack(self.root,box())
        self.address=label(foot,"","addr",True);self.address.set_selectable(True)
        if Path('/usr/bin/gnome-control-center').is_file():
            button(foot,ui("声音设置", "Sound settings"),lambda _b:subprocess.Popen(['/usr/bin/gnome-control-center','sound']))
        self.power=button(foot,ui("开始接收", "Start receiving"),self.toggle,True)
        self.power.set_tooltip_text(ui("开始或停止当前接收服务。关闭窗口后，服务可继续在后台运行。", "Start or stop this receiver. Closing the window leaves the service running."))
        self.last=None;self.current=None;self.count=0;self.peak=0
        self.timer=None
        self.busy=False
    def tick(self,rotate=False):
        if self.busy:return True
        self.count+=1
        try:
            v=read("rotate" if rotate else ("pair" if not self.last or self.count%20==0 else "status"))
        except (OSError,ValueError):
            self.last=None;self.current=None;self.qr.clear();self.pin.set_text("···· ····")
            self.state.set_text(ui("接收已停止", "Stopped"));self.address.set_text(ui("点击「开始接收」重新连接", "Start receiving to reconnect"))
            self.power.set_label(ui("开始接收", "Start receiving"));self.change.set_sensitive(False);self.cert.set_sensitive(False)
            self.device.set_text(ui("未连接", "Offline"));self.usage.set_text("")
            self.peak=0;self.bar.set_value(0)
            self.power.set_name("main");self.change.set_label(ui("更换配对码", "Reset PIN"))
            style(self.qr,"offline",True);style(self.badge,"warning",True)
            style(self.device,"warning",False);style(self.change,"disconnect",False)
            return True
        self.current=v
        self.power.set_name("power")
        style(self.qr,"offline",False)
        style(self.badge,"warning",v["Muted"])
        style(self.device,"warning",not v["Driver"])
        style(self.change,"disconnect",v["Active"])
        if v.get("PIN") and (not self.last or v['Link']!=self.last['Link']):
            loader=GdkPixbuf.PixbufLoader.new_with_type('png')
            loader.write(base64.b64decode(v['QR']));loader.close()
            self.qr.set_from_pixbuf(loader.get_pixbuf().scale_simple(205,205,GdkPixbuf.InterpType.NEAREST))
            self.last=v;self.pin.set_text(v['PIN'][:4]+' '+v['PIN'][4:])
        self.device.set_text(ui("Phone Mic  ·  默认输入", "Phone Mic  ·  Default") if v['Default'] else ui("Phone Mic  ·  可用", "Phone Mic  ·  Ready"))
        if not v['Driver']:self.device.set_text(ui("检查 PipeWire", "Check PipeWire"))
        self.usage.set_text(ui("应用正在收音", "Input in use") if v['Reading'] else ui("输入空闲", "Input idle"))
        self.state.set_text(ui("手机已静音", "Phone muted") if v['Muted'] else ui("正在传音", "Streaming") if v['Frames'] else ui("已连接，等待声音", "Waiting for audio") if v['Active'] else ui("等待手机连接", "Waiting for phone"))
        self.change.set_label(ui("断开并换码", "Disconnect and reset") if v['Active'] else ui("更换配对码", "Reset PIN"))
        self.change.set_sensitive(True);self.cert.set_sensitive(True)
        self.power.set_label(ui("停止接收", "Stop receiving"));self.address.set_text(v['Address'])
        self.peak=max(self.peak*.45,min(1,max(0,1+math.log10(max(1e-6,v['Level']))/3))) if v['Active'] and not v['Muted'] else 0
        self.bar.set_value(round(self.peak*METER_BARS))
        return True
    def rotate(self,widget): self.tick(True)
    def toggle(self,widget):
        action='stop' if self.current else 'start'
        self.busy=True
        self.power.set_sensitive(False)
        p=subprocess.Popen(['/usr/bin/systemctl','--user',action,'phone-mic.service'])
        def done():
            if p.poll() is None:return True
            self.power.set_sensitive(True);self.busy=False;self.last=None;self.tick()
            if p.returncode:self.state.set_text(ui("请检查用户服务", "Check the user service"))
            return False
        GLib.timeout_add(250,done)
    def show_cert(self,widget):
        v=self.current
        if not v:return
        d=Gtk.MessageDialog(transient_for=self.win,modal=True,message_type=Gtk.MessageType.INFO,
                            buttons=Gtk.ButtonsType.CLOSE,text=ui("核对服务器证书", "Verify the receiver certificate"))
        d.format_secondary_text(ui("浏览器使用麦克风需要 HTTPS。请在可信的局域网中使用，并核对地址和证书。若需安装证书，只将公开的 .cer 文件传给自己的手机。信任证书会更改手机安全设置。\n\n", "Browsers require HTTPS to use a microphone. Check the address and certificate on a trusted LAN. Transfer only the public .cer to your own phone. Adding a root changes the phone’s trust settings.\n\n")+v['Address']+
        ui("\n\n本地根证书 SHA-256\n", "\n\nLocal root SHA-256\n")+v['Root'][:32]+"\n"+v['Root'][32:]+ui("\n\n网站证书 SHA-256\n", "\n\nWebsite SHA-256\n")+v['Leaf'][:32]+"\n"+v['Leaf'][32:])
        d.add_button(ui("打开证书文件夹", "Open certificate folder"),1)
        response=d.run();d.destroy()
        if response==1:
            Gio.AppInfo.launch_default_for_uri(Path(v['CertPath']).parent.as_uri(),None)

def main():
    app=Gtk.Application(application_id="local.phonemic.LinuxPanel")
    def activate(a):
        if a.get_windows():a.get_windows()[0].present();return
        w=Gtk.ApplicationWindow(application=a)
        controller=Panel(w)
        controller.tick()
        controller.timer=GLib.timeout_add(350,controller.tick)
        w.connect('destroy',lambda _:GLib.source_remove(controller.timer))
        w.show_all()
    app.connect("activate",activate)
    return app.run(None)
if __name__=='__main__':raise SystemExit(main())
