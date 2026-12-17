package main

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"unsafe"

	qrcode "github.com/skip2/go-qrcode"
	"golang.org/x/sys/windows"
	"local/phonemic/internal/wave"
)

var chinese = func() bool {
	lang, _, _ := windows.NewLazySystemDLL("kernel32.dll").NewProc("GetUserDefaultUILanguage").Call()
	return lang&0x3ff == 0x04 // PRIMARYLANGID == LANG_CHINESE
}()

// Native controls run on the message-pump thread. Go owns the TLS listener,
// random pairing state and WinMM queue. Closing the window stops the receiver.
var (
	user        = windows.NewLazySystemDLL("user32.dll")
	gdi         = windows.NewLazySystemDLL("gdi32.dll")
	shell       = windows.NewLazySystemDLL("shell32.dll")
	create      = user.NewProc("CreateWindowExW")
	defaultProc = user.NewProc("DefWindowProcW")
	sendMessage = user.NewProc("SendMessageW")
	setText     = user.NewProc("SetWindowTextW")
	enable      = user.NewProc("EnableWindow")
	fill        = user.NewProc("FillRect")
	app         *winPanel
	// Keep the queue rooted even if a failing driver still owns a pinned buffer.
	speaker = &winSink{queue: wave.Queue{Backend: wave.WinMM{}}}
)

const (
	wmCommand     = 0x111
	wmPaint       = 15
	wmDestroy     = 2
	wmTimer       = 0x113
	cbGetSel      = 0x147
	cbSetSel      = 0x14e
	cbAdd         = 0x143
	idNet         = 10
	idToggle      = 11
	idRotate      = 12
	idCertificate = 13
	idSound       = 14
	idCable       = 15
)

type windowClass struct {
	Size, Style                        uint32
	Proc                               uintptr
	ExtraClass, ExtraWindow            int32
	Instance, Icon, Cursor, Background uintptr
	Menu, Name                         *uint16
	SmallIcon                          uintptr
}
type rect struct{ Left, Top, Right, Bottom int32 }
type paintData struct {
	DC              uintptr
	Erase           int32
	Area            rect
	Restore, Update int32
	Reserved        [32]byte
}
type windowMessage struct {
	Window         uintptr
	Msg            uint32
	WParam, LParam uintptr
	Time           uint32
	X, Y           int32
	Private        uint32
}
type winPanel struct {
	hwnd, instance, normal, bold, title, net, toggle, rotate, cert, status, driver, link, pin, meter uintptr
	ips                                                                                              []endpoint
	srv                                                                                              *server
	code                                                                                             [][]bool
	dpi                                                                                              int
	failed                                                                                           error
	quiet                                                                                            bool
}

func wide(s string) *uint16 { v, _ := windows.UTF16PtrFromString(s); return v }
func label(h uintptr, s string) {
	setText.Call(h, uintptr(unsafe.Pointer(wide(s))))
}
func activate(h uintptr, yes bool) {
	var bit uintptr
	if yes {
		bit = 1
	}
	enable.Call(h, bit)
}
func message(h uintptr, txt string, flags uintptr) uintptr {
	result, _, _ := user.NewProc("MessageBoxW").Call(h, uintptr(unsafe.Pointer(wide(txt))), uintptr(unsafe.Pointer(wide("Phone Mic"))), flags)
	return result
}
func show(h uintptr, path string) {
	r, _, _ := shell.NewProc("ShellExecuteW").Call(h, uintptr(unsafe.Pointer(wide("open"))), uintptr(unsafe.Pointer(wide(path))), 0, 0, 1)
	if r <= 32 {
		message(h, ui("无法打开。\n", "Could not open\n")+path, 16)
	}
}
func (u *winPanel) px(v int) int { return (v*u.dpi + 48) / 96 }
func (u *winPanel) font(height, weight int) uintptr {
	h, _, _ := gdi.NewProc("CreateFontW").Call(uintptr(-u.px(height)), 0, 0, 0, uintptr(weight), 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(wide("Microsoft YaHei UI"))))
	return h
}
func (u *winPanel) control(kind, txt string, id, style, x, y, w, h int, font uintptr) uintptr {
	child, _, err := create.Call(0, uintptr(unsafe.Pointer(wide(kind))), uintptr(unsafe.Pointer(wide(txt))), uintptr(0x50000000|style), uintptr(u.px(x)), uintptr(u.px(y)), uintptr(u.px(w)), uintptr(u.px(h)), u.hwnd, uintptr(id), u.instance, 0)
	if child == 0 {
		u.failed = fmt.Errorf(ui("创建控件失败 %w", "Could not create control %w"), err)
		return 0
	}
	sendMessage.Call(child, 0x30, font, 1)
	return child
}
func (u *winPanel) controls() {
	u.normal = u.font(15, 400)
	u.bold = u.font(17, 600)
	u.title = u.font(27, 700)
	text := func(s string, x, y, w, h int, font uintptr) uintptr {
		return u.control("STATIC", s, 0, 0, x, y, w, h, font)
	}
	button := func(s string, id, x, y, w int) uintptr {
		return u.control("BUTTON", s, id, 0x10000, x, y, w, 37, u.normal)
	}
	text("Phone Mic", 24, 17, 260, 40, u.title)
	text(ui("局域网", "LAN"), 300, 26, 68, 28, u.normal)
	u.net = u.control("COMBOBOX", "", idNet, 0x10203, 370, 21, 296, 220, u.normal)
	for _, ip := range u.ips {
		name := ip.IP + "   " + ip.Interface
		sendMessage.Call(u.net, cbAdd, 0, uintptr(unsafe.Pointer(wide(name))))
	}
	if len(u.ips) > 0 {
		sendMessage.Call(u.net, cbSetSel, 0, 0)
	}
	text(ui("1   用手机扫描二维码", "1   Scan with your phone"), 300, 84, 355, 30, u.bold)
	text(ui("手机与电脑连接同一局域网。在浏览器中允许麦克风，点击「开始传音」。", "Join the same LAN. Tap Start streaming and allow microphone access."), 300, 118, 355, 55, u.normal)
	text(ui("2   选择录音设备", "2   Select your microphone"), 300, 183, 355, 30, u.bold)
	text(ui("在通话或录音应用中选择 CABLE Output。请保留原有的扬声器设置。", "Choose CABLE Output in your app. Leave your speakers unchanged."), 300, 217, 355, 55, u.normal)
	u.driver = text("", 300, 275, 360, 46, u.normal)
	u.pin = text("", 28, 317, 259, 32, u.bold)
	u.link = text("", 28, 355, 262, 42, u.normal)
	u.status = text("", 300, 325, 365, 30, u.bold)
	u.meter = text("", 300, 358, 369, 38, u.normal)
	u.toggle = button(ui("开始接收", "Start"), idToggle, 24, 408, 119)
	u.rotate = button(ui("断开并换码", "Reset PIN"), idRotate, 151, 408, 124)
	u.cert = button(ui("证书说明", "Certificates"), idCertificate, 284, 408, 120)
	button(ui("声音设置", "Sound"), idSound, 413, 408, 117)
	button(ui("VB-CABLE 官网", "VB-CABLE"), idCable, 539, 408, 132)
}
func (u *winPanel) draw() {
	var data paintData
	dc, _, _ := user.NewProc("BeginPaint").Call(u.hwnd, uintptr(unsafe.Pointer(&data)))
	defer user.NewProc("EndPaint").Call(u.hwnd, uintptr(unsafe.Pointer(&data)))
	white, _, _ := gdi.NewProc("GetStockObject").Call(0)
	black, _, _ := gdi.NewProc("GetStockObject").Call(4)
	square := func(x, y, w, h int, brush uintptr) {
		area := rect{int32(x), int32(y), int32(x + w), int32(y + h)}
		fill.Call(dc, uintptr(unsafe.Pointer(&area)), brush)
	}
	x, y, size := u.px(24), u.px(66), u.px(240)
	square(x, y, size, size, white)
	n := len(u.code)
	if n == 0 {
		return
	}
	cell := size / n
	pad := (size - cell*n) / 2
	for j, row := range u.code {
		for i := 0; i < n; {
			if !row[i] {
				i++
				continue
			}
			start := i
			for i < n && row[i] {
				i++
			}
			square(x+pad+start*cell, y+pad+j*cell, cell*(i-start), cell, black)
		}
	}
}
func (u *winPanel) refresh() {
	active := u.srv != nil
	activate(u.net, !active)
	activate(u.cert, active)
	activate(u.rotate, active)
	u.code = nil
	if active {
		s := u.srv.status()
		if q, e := qrcode.New(s.URL, qrcode.Medium); e == nil {
			u.code = q.Bitmap()
		}
		label(u.link, strings.SplitN(s.URL, "#", 2)[0])
		label(u.pin, ui("配对码    ", "PIN    ")+s.PIN[:4]+"  "+s.PIN[4:])
		label(u.toggle, ui("停止接收", "Stop"))
	} else {
		label(u.toggle, ui("开始接收", "Start"))
		label(u.pin, ui("接收已停止", "Stopped"))
		label(u.link, ui("启动后生成新的配对码", "Start to get a new PIN"))
	}
	u.tick()
	user.NewProc("InvalidateRect").Call(u.hwnd, 0, 1)
}
func (u *winPanel) tick() {
	if u.srv == nil {
		label(u.driver, "")
		label(u.status, ui("等待开始接收", "Ready to start"))
		label(u.meter, "")
		if len(u.ips) == 0 {
			label(u.status, ui("连接 Wi-Fi 或网线后再点开始", "Connect to Wi-Fi or Ethernet"))
		}
		return
	}
	s := u.srv.status()
	if s.Driver && s.AudioError == 0 {
		label(u.driver, ui("已找到 VB-CABLE 虚拟音频线", "VB-CABLE ready"))
	} else {
		label(u.driver, ui("仅测音量。请检查 VB-CABLE，安装后重启电脑并重新连接。", "Meter only. Install VB-CABLE, restart and reconnect."))
	}
	status := ui("等待手机连接", "Waiting for phone")
	switch {
	case s.Error != "":
		status = ui("连接中断，请重新开始接收", "Offline. Restart the receiver.")
	case s.Muted:
		status = ui("手机已静音", "Phone muted")
	case s.Routing:
		status = ui("正在向 CABLE Input 传音", "Streaming to CABLE Input")
	case s.Active:
		status = ui("已收到手机信号", "Receiving audio")
	}
	label(u.status, status)
	level := min(20, int(math.Sqrt(s.Level)*28))
	label(u.meter, ui("输入音量   ", "Level   ")+strings.Repeat("▮", level)+strings.Repeat("·", 20-level))
}
func (u *winPanel) stop() {
	if u.srv != nil {
		u.srv.stop()
		u.srv = nil
	}
}
func (u *winPanel) start() error {
	if u.srv != nil {
		return nil
	}
	if len(u.ips) == 0 {
		u.ips = addresses()
		for _, ip := range u.ips {
			sendMessage.Call(u.net, cbAdd, 0, uintptr(unsafe.Pointer(wide(ip.IP+"   "+ip.Interface))))
		}
		sendMessage.Call(u.net, cbSetSel, 0, 0)
	}
	i, _, _ := sendMessage.Call(u.net, cbGetSel, 0, 0)
	if i >= uintptr(len(u.ips)) {
		return errors.New(ui("请连接局域网后重试", "Connect to your local network and try again"))
	}
	dir := os.Getenv("LOCALAPPDATA")
	if dir == "" || !filepath.IsAbs(dir) {
		return errors.New(ui("无法定位当前用户目录", "Could not find your user folder"))
	}
	s, err := launch(filepath.Join(dir, "Phone Mic", "TLS"), u.ips[i].IP, false, speaker)
	if err != nil {
		return err
	}
	u.srv = s
	return nil
}
func (u *winPanel) command(id uintptr) {
	switch id {
	case idToggle:
		if u.srv != nil {
			u.stop()
		} else if err := u.start(); err != nil {
			message(u.hwnd, err.Error(), 16)
		}
		u.refresh()
	case idRotate:
		if u.srv != nil {
			u.srv.rotate()
			u.refresh()
		}
	case idCertificate:
		if u.srv == nil {
			return
		}
		v := u.srv.status()
		detail := ui("请核对手机上的网址与证书指纹，仅在可信设备上操作。如需证书，请只复制公开的 .cer 文件。信任证书会更改手机的安全设置。\n\n根证书 SHA-256\n", "Verify the address and fingerprints on your phone. Only transfer the public .cer to your own device. Trusting a certificate changes the phone’s security settings.\n\nRoot SHA-256\n") + v.Root + ui("\n\n网站证书 SHA-256\n", "\n\nWebsite SHA-256\n") + v.Leaf + ui("\n\n打开公开证书所在文件夹？", "\n\nOpen the public certificate folder?")
		if message(u.hwnd, detail, 0x24) == 6 {
			show(u.hwnd, filepath.Dir(v.CertPath))
		}
	case idSound:
		show(u.hwnd, "ms-settings:sound")
	case idCable:
		show(u.hwnd, "https://vb-audio.com/Cable/")
	}
}
func wndProc(h, msg, w, l uintptr) uintptr {
	u := app
	if u != nil && h == u.hwnd {
		switch msg {
		case wmPaint:
			u.draw()
			return 0
		case wmTimer:
			u.tick()
			return 0
		case wmCommand:
			u.command(w & 0xffff)
			return 0
		case wmDestroy:
			u.stop()
			for _, f := range []uintptr{u.normal, u.bold, u.title} {
				if f != 0 {
					gdi.NewProc("DeleteObject").Call(f)
				}
			}
			if !u.quiet {
				user.NewProc("PostQuitMessage").Call(0)
			}
			return 0
		}
	}
	result, _, _ := defaultProc.Call(h, msg, w, l)
	return result
}
func newWindow(ips []endpoint, quiet bool) (*winPanel, error) {
	user.NewProc("SetProcessDPIAware").Call()
	dpi, _, _ := user.NewProc("GetDpiForSystem").Call()
	if dpi == 0 {
		dpi = 96
	}
	module, _, _ := windows.NewLazySystemDLL("kernel32.dll").NewProc("GetModuleHandleW").Call(0)
	u := &winPanel{instance: module, dpi: int(dpi), ips: ips, quiet: quiet}
	app = u
	name := wide("PhoneMicLANReceiver")
	cursor, _, _ := user.NewProc("LoadCursorW").Call(0, 32512)
	icon, _, _ := user.NewProc("LoadIconW").Call(0, 32512)
	cls := windowClass{Proc: windows.NewCallback(wndProc), Instance: module, Cursor: cursor, Icon: icon, Name: name, Background: 16}
	cls.Size = uint32(unsafe.Sizeof(cls))
	if ok, _, err := user.NewProc("RegisterClassExW").Call(uintptr(unsafe.Pointer(&cls))); ok == 0 && err != windows.ERROR_CLASS_ALREADY_EXISTS {
		return nil, err
	}
	// Center within the Windows work area, keeping controls keyboard-accessible.
	var area rect
	user.NewProc("SystemParametersInfoW").Call(48, 0, uintptr(unsafe.Pointer(&area)), 0)
	const style = 0x02ca0000 // WS_CLIPCHILDREN | CAPTION | SYSMENU | MINIMIZEBOX
	bounds := rect{Right: int32(u.px(696)), Bottom: int32(u.px(467))}
	user.NewProc("AdjustWindowRect").Call(uintptr(unsafe.Pointer(&bounds)), style, 0)
	w, h := bounds.Right-bounds.Left, bounds.Bottom-bounds.Top
	x, y := area.Left+max(0, (area.Right-area.Left-w)/2), area.Top+max(0, (area.Bottom-area.Top-h)/2)
	var err error
	u.hwnd, _, err = create.Call(0, uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(wide(ui("Phone Mic  ·  手机麦克风", "Phone Mic  ·  Virtual microphone")))), style, uintptr(x), uintptr(y), uintptr(w), uintptr(h), 0, 0, module, 0)
	if u.hwnd == 0 {
		return nil, err
	}
	u.controls()
	if u.failed != nil {
		user.NewProc("DestroyWindow").Call(u.hwnd)
		return nil, u.failed
	}
	return u, nil
}
func main() {
	runtime.LockOSThread()
	u, err := newWindow(addresses(), false)
	if err != nil {
		message(0, err.Error(), 16)
		return
	}
	if len(u.ips) > 0 {
		err = u.start()
	}
	u.refresh()
	user.NewProc("ShowWindow").Call(u.hwnd, 5)
	if err != nil {
		message(u.hwnd, err.Error(), 16)
	}
	user.NewProc("SetTimer").Call(u.hwnd, 1, 350, 0)
	var m windowMessage
	for {
		r, _, _ := user.NewProc("GetMessageW").Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		addr := uintptr(unsafe.Pointer(&m))
		if used, _, _ := user.NewProc("IsDialogMessageW").Call(u.hwnd, addr); used == 0 {
			user.NewProc("TranslateMessage").Call(addr)
			user.NewProc("DispatchMessageW").Call(addr)
		}
	}
	u.stop()
}
