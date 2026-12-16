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

HERE=Path(__file__).resolve().parent
SOCK=Path(os.getenv("XDG_RUNTIME_DIR", "/run/user/"+str(os.getuid())))/"phone-mic/control.sock"
STYLE=b"""
#phone { background-color:#0c2024; }
#phone label { color:#ecf6f2; font: 14px 'Noto Sans CJK SC',sans-serif; }
#phone label#brand { font-size:25px; font-weight:bold; }
#phone label#sub { font-size:13px; color:#afc8c5; }
#phone label#state { font-size:14px; font-weight:bold; color:#99f4ce; }
#phone label#step { font-size:16px; font-weight: bold; }
#phone label#pin { font: bold 22px monospace; letter-spacing:2px; }
#phone label#addr { font: 14px monospace; color:#aaf6d7; }
#phone #number { background:#1d403f; border-radius:15px; color:#92f3c9; font:bold 14px sans-serif; }
#phone #meterbox { background:#143136; border-radius:15px; padding:14px 17px; }
#phone #qr { background:white; padding:10px; border-radius:14px; }
#phone progressbar trough { background:#345055; border:none; border-radius:6px; min-height:9px; }
#phone progressbar progress { background:#8cefc6; border:none; border-radius:6px; min-height:9px; }
#phone button { background:#214347; border:none; border-radius:8px; box-shadow:none; text-shadow:none; padding:6px 12px; color:white; }
#phone button:hover { background:#31585a; }
#phone button:disabled { opacity:0.4; }
#phone button label { font-size:13px; }
#phone button#main { background:#136b5b; }
#phone button#main:hover { background:#167f69; }
"""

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
        self.root=box(True,18);self.root.set_border_width(24)
        win.add(self.root)
        head=pack(self.root,box())
        icon=GdkPixbuf.Pixbuf.new_from_file_at_size(str(HERE/"phone-mic.png"),38,38)
        pack(head,Gtk.Image.new_from_pixbuf(icon))
        label(head,"Phone Mic","brand")
        label(head,"Linux  ·  "+socket.gethostname(),"sub",True)
        self.state=label(head,"正在检查服务","state")
        body=pack(self.root,box(False,28))
        left=pack(body,box(True,10))
        self.qr=pack(left,Gtk.Image());self.qr.set_size_request(220,220);self.qr.set_name('qr')
        line=pack(left,box(False,12)); label(line,"配对码","sub",True,1)
        self.pin=label(line,"···· ····","pin",True)
        right=pack(body,box(True,15),True)
        right.set_valign(Gtk.Align.CENTER)
        for n,title,bodytext in [
          ("1","用手机相机扫码","连接同一局域网，在 Safari 或 Chrome 打开。"),
          ("2","点击「开始传音」","允许手机访问麦克风，保持网页在前台。"),
          ("3","在 Linux 应用中选择 Phone Mic","允许应用收音，也可用系统默认输入。")]:
            row=pack(right,box(False,10))
            step=label(row,n,"number",False,.5);step.set_size_request(28,28);step.set_valign(Gtk.Align.START)
            t=pack(row,box(True,4))
            label(t,title,"step");label(t,bodytext)
        actions=pack(right,box())
        self.change=button(actions,"更换配对码",self.rotate,True)
        self.cert=button(actions,"证书说明",self.show_cert)
        mid=pack(self.root,box(True,12));mid.set_name("meterbox")
        status=pack(mid,box())
        label(status,"手机音量","sub",True)
        self.usage=label(status)
        self.device=label(status,"","state")
        self.bar=pack(mid,Gtk.ProgressBar());self.bar.set_show_text(False)
        foot=pack(self.root,box())
        self.address=label(foot,"","addr",True);self.address.set_selectable(True)
        if Path('/usr/bin/gnome-control-center').is_file():
            button(foot,"声音设置",lambda _b:subprocess.Popen(['/usr/bin/gnome-control-center','sound']))
        self.power=button(foot,"开始接收",self.toggle)
        self.power.set_tooltip_text("开始或停止当前接收服务。关闭窗口后，服务可继续在后台运行。")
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
            self.state.set_text("接收已停止");self.address.set_text("点击「开始接收」重新连接")
            self.power.set_label("开始接收");self.change.set_sensitive(False);self.cert.set_sensitive(False)
            self.device.set_text("未连接");self.usage.set_text("");self.bar.set_fraction(0)
            return True
        self.current=v
        if v.get("PIN") and (not self.last or v['Link']!=self.last['Link']):
            loader=GdkPixbuf.PixbufLoader.new_with_type('png')
            loader.write(base64.b64decode(v['QR']));loader.close()
            self.qr.set_from_pixbuf(loader.get_pixbuf().scale_simple(205,205,GdkPixbuf.InterpType.NEAREST))
            self.last=v;self.pin.set_text(v['PIN'][:4]+' '+v['PIN'][4:])
        self.device.set_text("Phone Mic  ·  默认输入" if v['Default'] else "Phone Mic  ·  可选")
        if not v['Driver']:self.device.set_text("检查 PipeWire")
        self.usage.set_text("应用正在收音" if v['Reading'] else "输入空闲")
        self.state.set_text("手机已静音" if v['Muted'] else "正在传音" if v['Frames'] else "已连接，等待声音" if v['Active'] else "等待手机连接")
        self.change.set_label("断开并换码" if v['Active'] else "更换配对码")
        self.change.set_sensitive(True);self.cert.set_sensitive(True)
        self.power.set_label("停止接收");self.address.set_text(v['Address'])
        self.peak=max(self.peak*.45,min(1,max(0,1+math.log10(max(1e-6,v['Level']))/3))) if v['Active'] and not v['Muted'] else 0
        self.bar.set_fraction(self.peak)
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
            if p.returncode:self.state.set_text("请检查用户服务")
            return False
        GLib.timeout_add(250,done)
    def show_cert(self,widget):
        v=self.current
        if not v:return
        d=Gtk.MessageDialog(transient_for=self.win,modal=True,message_type=Gtk.MessageType.INFO,
                            buttons=Gtk.ButtonsType.CLOSE,text="核对服务器证书")
        d.format_secondary_text("浏览器使用麦克风需要 HTTPS。请在可信的局域网中使用，并核对地址和证书。若需安装证书，只将公开的 .cer 文件传给自己的手机。信任证书会更改手机安全设置。\n\n"+v['Address']+
        "\n\n本地根证书 SHA-256\n"+v['Root'][:32]+"\n"+v['Root'][32:]+"\n\n网站证书 SHA-256\n"+v['Leaf'][:32]+"\n"+v['Leaf'][32:])
        d.add_button('打开证书文件夹',1)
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
