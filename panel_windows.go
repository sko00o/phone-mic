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
	"local/phonemic/internal/update"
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
	wmDrawItem    = 0x2b
	wmPrintClient = 0x318
	idNet         = 10
	idToggle      = 11
	idRotate      = 12
	idCertificate = 13
	idSound       = 14
	idCable       = 15
	idUpdate      = 16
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
	hwnd, instance                            uintptr
	normal, bold, title, digits, small        uintptr
	net, toggle, rotate, cert, cable, upgrade *winItem
	status, driver, link, pin, meter, qr      *winItem
	routeTitle, routeHint                     *winItem
	views                                     map[uintptr]*winItem
	selected, bars                            int
	peak                                      float64
	ips                                       []endpoint
	srv                                       *server
	code                                      [][]bool
	dpi                                       int
	failed                                    error
	quiet                                     bool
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
func (u *winPanel) controls() {
	u.views = make(map[uintptr]*winItem)
	face := ui("Microsoft YaHei UI", "Segoe UI")
	u.normal = u.font(face, 14, 400)
	u.bold = u.font(face, 16, 600)
	u.title = u.font("Segoe UI", 26, 700)
	u.digits = u.font("Consolas", 20, 600)
	u.small = u.font(face, 13, 400)

	u.item(icon, 0, "", 28, 24, 34, 34, 0)
	u.item(text, 0, "Phone Mic", 73, 21, 151, 40, u.title)
	u.item(caption, 0, "v"+buildVersion, 226, 28, 82, 30, u.normal)
	u.upgrade = u.item(button, idUpdate, ui("检查更新", "Check updates"), 319, 24, 157, 34, u.small)
	u.status = u.item(badge, 0, "", 492, 24, 176, 34, u.normal)

	u.qr = u.item(matrix, 0, ui("手机配对二维码", "Pairing QR code"), 28, 84, 228, 228, 0)
	u.item(pinCaption, 0, ui("配对码", "PIN"), 28, 322, 82, 30, u.normal)
	u.pin = u.item(text, 0, "", 120, 322, 136, 30, u.digits)
	step := func(n, title, body string, y int) (*winItem, *winItem) {
		u.item(number, 0, n, 289, y, 28, 28, u.normal)
		return u.item(text, 0, title, 329, y, 339, 26, u.bold),
			u.item(description, 0, body, 329, y+29, 339, 42, u.normal)
	}
	step("1", ui("用手机相机扫码", "Scan with your phone"),
		ui("连接同一局域网，用 Safari 或 Chrome 打开。", "Join the same network as this PC. Open the link in Safari or Chrome."), 83)
	step("2", ui("点击「开始传音」", "Tap “Start streaming”"),
		ui("允许网页访问麦克风，保持页面在前台。", "Allow microphone access and keep the page visible."), 159)
	u.routeTitle, u.routeHint = step("3", "", "", 235)
	u.rotate = u.item(button, idRotate, "", 289, 314, 147, 36, u.normal)
	u.cert = u.item(button, idCertificate, ui("证书说明", "Certificates"), 446, 314, 104, 36, u.normal)
	u.cable = u.item(button, idCable, ui("驱动官网", "VB-CABLE"), 560, 314, 108, 36, u.normal)

	u.item(meterTitle, 0, ui("手机音量", "Phone level"), 46, 379, 114, 26, u.normal)
	u.driver = u.item(route, 0, "", 161, 379, 364, 26, u.normal)
	u.item(sound, idSound, ui("声音设置", "Sound settings"), 535, 377, 118, 30, u.normal)
	u.meter = u.item(levels, 0, "", 46, 418, 604, 10, 0)
	u.net = u.item(netButton, idNet, "", 28, 467, 230, 36, u.normal)
	u.link = u.item(caption, 0, "", 276, 467, 255, 36, u.small)
	u.toggle = u.item(button, idToggle, "", 538, 467, 130, 36, u.normal)
}

func (u *winPanel) refresh() {
	on := u.srv != nil
	activate(u.net.h, !on && len(u.ips) > 0)
	activate(u.cert.h, on)
	activate(u.rotate.h, on)
	u.code = nil
	var s stateView
	if on {
		s = u.srv.status()
		if q, err := qrcode.New(s.URL, qrcode.Medium); err == nil {
			u.code = q.Bitmap()
		}
		u.link.set(strings.SplitN(s.URL, "#", 2)[0])
		u.pin.set(s.PIN[:4] + " " + s.PIN[4:])
		u.toggle.set(ui("停止接收", "Stop receiving"))
	} else {
		u.toggle.set(ui("开始接收", "Start receiving"))
		u.pin.set("---- ----")
		u.link.set(ui("开始接收后生成新的配对码", "Start to get a new PIN"))
	}
	u.updateNetwork()
	u.qr.invalidate()
	u.present(on, s)
}

func (u *winPanel) tick() {
	if !u.quiet {
		if finishDesktop(u.srv) {
			u.srv = nil
			_ = u.start()
			u.refresh()
		}
		active := u.srv != nil && u.srv.status().Active
		info := updateLabel(upgrades.State(), chinese, active)
		if info.Done {
			user.NewProc("DestroyWindow").Call(u.hwnd)
			return
		}
		u.upgrade.set(info.Text)
		u.upgrade.warn(info.Offer)
		activate(u.upgrade.h, !info.Disabled)
	}
	if u.srv != nil {
		u.present(true, u.srv.status())
	}
}

// A working phone connection does not imply that Windows can record it.
func (u *winPanel) present(on bool, s stateView) {
	status := ui("等待手机连接", "Waiting for phone")
	switch {
	case !on:
		status = ui("接收已停止", "Stopped")
		if len(u.ips) == 0 {
			u.link.set(ui("连接局域网后再开始接收", "Connect to a local network first"))
		}
	case s.Error != "":
		status = ui("接收中断", "Receiver offline")
	case s.Muted:
		status = ui("手机已静音", "Phone muted")
	case s.Routing:
		status = ui("正在传音", "Streaming")
	case s.Active && s.Frames > 0:
		status = ui("已收到手机音频", "Receiving audio")
	case s.Active:
		status = ui("等待音频", "Waiting for audio")
	}
	u.status.warn(!on || s.Muted || s.Error != "")
	u.status.set(status)
	u.driver.warn(on && (!s.Driver || s.AudioError != 0 || s.Error != ""))
	title := ui("选择 CABLE Output 作为输入", "Choose CABLE Output as input")
	hint := ui("在录音或通话应用中选择它。扬声器保持原样。", "Select it in your calling or recording app. Keep your speakers unchanged.")
	switch {
	case !on:
		u.driver.set(ui("未连接", "Offline"))
	case s.Error != "":
		u.driver.set(ui("请重新开始接收", "Restart the receiver"))
	case !s.Driver:
		title = ui("安装虚拟音频线 VB-CABLE", "Install VB-CABLE")
		hint = ui("按官网说明重启后，在应用中选 CABLE Output。", "Install the driver and restart your PC. Then select CABLE Output in your app.")
		u.driver.set(ui("仅测音量 · 未检测到 VB-CABLE", "Meter only · VB-CABLE not detected"))
	case s.AudioError != 0:
		u.driver.set(ui("仅测音量 · 请重新传音", "Meter only · Restart the stream"))
	default:
		u.driver.set(ui("VB-CABLE · 已就绪", "VB-CABLE · Ready"))
	}
	u.routeTitle.set(title)
	u.routeHint.set(hint)
	u.rotate.warn(s.Active)
	u.cable.warn(on && !s.Driver)
	if s.Active {
		u.rotate.set(ui("断开并换码", "Disconnect & reset"))
	} else {
		u.rotate.set(ui("更换配对码", "Reset PIN"))
	}

	// Same -60 to 0 dB range as the Mac and Linux meters.
	u.peak = max(u.peak*0.45, min(1.0, max(0, 1+math.Log10(max(1e-6, s.Level))/3)))
	if !on || !s.Active || s.Muted || s.Error != "" {
		u.peak = 0
	}
	u.bars = int(math.Round(u.peak * meterBars))
	u.meter.set(fmt.Sprintf(ui("手机电平 %d%%", "Phone level %d%%"), u.bars*100/meterBars))
}

func (u *winPanel) updateNetwork() {
	if len(u.ips) == 0 {
		u.net.set(ui("未连接网络", "No network"))
		return
	}
	ip := u.ips[u.selected]
	name := ip.Interface + "  ·  " + ip.IP
	if u.srv == nil {
		name += "  ▾"
	}
	u.net.set(name)
}

// A native popup preserves keyboard navigation, including with long adapter names.
func (u *winPanel) chooseNetwork() {
	if u.srv != nil || len(u.ips) == 0 {
		return
	}
	menu, _, _ := user.NewProc("CreatePopupMenu").Call()
	if menu == 0 {
		return
	}
	defer user.NewProc("DestroyMenu").Call(menu)
	for i, ip := range u.ips {
		name := strings.ReplaceAll(ip.Interface, "&", "&&") + "  ·  " + ip.IP
		var flags uintptr
		if i == u.selected {
			flags = 8 // MF_CHECKED
		}
		user.NewProc("AppendMenuW").Call(menu, flags, uintptr(i+1), uintptr(unsafe.Pointer(wide(name))))
	}
	var r rect
	user.NewProc("GetWindowRect").Call(u.net.h, uintptr(unsafe.Pointer(&r)))
	id, _, _ := user.NewProc("TrackPopupMenu").Call(menu, 0x180, uintptr(r.Left), uintptr(r.Bottom), 0, u.hwnd, 0)
	if id > 0 && id <= uintptr(len(u.ips)) {
		u.selected = int(id) - 1
		u.updateNetwork()
	}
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
		u.selected = 0
	}
	if u.selected >= len(u.ips) {
		return errors.New(ui("请连接局域网后重试", "Connect to your local network and try again"))
	}
	dir := os.Getenv("LOCALAPPDATA")
	if dir == "" || !filepath.IsAbs(dir) {
		return errors.New(ui("无法定位当前用户目录", "Could not find your user folder"))
	}
	s, err := launch(filepath.Join(dir, "Phone Mic", "TLS"), u.ips[u.selected].IP, false, speaker)
	if err != nil {
		return err
	}
	u.srv = s
	return nil
}
func (u *winPanel) command(id uintptr) {
	switch id {
	case idUpdate:
		if !u.quiet {
			clickUpdate(u.srv)
			u.tick()
		}
	case idNet:
		u.chooseNetwork()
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
		case wmDrawItem:
			if v := u.views[w]; v != nil && l != 0 {
				u.drawControl(v, l)
				return 1
			}
		case wmPrintClient:
			u.background(w)
			return 0
		case wmPaint:
			var data paintData
			dc, _, _ := user.NewProc("BeginPaint").Call(h, uintptr(unsafe.Pointer(&data)))
			u.background(dc)
			user.NewProc("EndPaint").Call(h, uintptr(unsafe.Pointer(&data)))
			return 0
		case wmTimer:
			u.tick()
			return 0
		case wmCommand:
			u.command(w & 0xffff)
			return 0
		case wmDestroy:
			if !u.quiet {
				stopDesktopUpdates()
			}
			u.stop()
			for _, f := range []uintptr{u.normal, u.bold, u.title, u.digits, u.small} {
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
	return windowAtDPI(ips, quiet, int(dpi))
}

func windowAtDPI(ips []endpoint, quiet bool, dpi int) (*winPanel, error) {
	module, _, _ := windows.NewLazySystemDLL("kernel32.dll").NewProc("GetModuleHandleW").Call(0)
	u := &winPanel{instance: module, dpi: dpi, ips: ips, quiet: quiet}
	app = u
	name := wide("PhoneMicLANReceiver")
	cursor, _, _ := user.NewProc("LoadCursorW").Call(0, 32512)
	cls := windowClass{Proc: windows.NewCallback(wndProc), Instance: module, Cursor: cursor, Icon: receiverIcon, Name: name}
	cls.Size = uint32(unsafe.Sizeof(cls))
	if ok, _, err := user.NewProc("RegisterClassExW").Call(uintptr(unsafe.Pointer(&cls))); ok == 0 && err != windows.ERROR_CLASS_ALREADY_EXISTS {
		return nil, err
	}
	// Center within the Windows work area, keeping controls keyboard-accessible.
	var area rect
	user.NewProc("SystemParametersInfoW").Call(48, 0, uintptr(unsafe.Pointer(&area)), 0)
	const style = 0x02ca0000 // WS_CLIPCHILDREN | CAPTION | SYSMENU | MINIMIZEBOX
	var bounds rect
	user.NewProc("AdjustWindowRect").Call(uintptr(unsafe.Pointer(&bounds)), style, 0)
	borderX, borderY := bounds.Right-bounds.Left, bounds.Bottom-bounds.Top
	// Small screens with large scaling can otherwise lose the footer controls.
	if area.Right > area.Left && area.Bottom > area.Top {
		u.dpi = fitDPI(dpi, int(area.Right-area.Left-borderX), int(area.Bottom-area.Top-borderY))
	}
	w, h := int32(u.px(panelWidth))+borderX, int32(u.px(panelHeight))+borderY
	x, y := area.Left+max(0, (area.Right-area.Left-w)/2), area.Top+max(0, (area.Bottom-area.Top-h)/2)
	var err error
	u.hwnd, _, err = create.Call(0, uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(wide("Phone Mic"))), style, uintptr(x), uintptr(y), uintptr(w), uintptr(h), 0, 0, module, 0)
	if u.hwnd == 0 {
		return nil, err
	}
	u.darkCaption()
	u.controls()
	if u.failed != nil {
		user.NewProc("DestroyWindow").Call(u.hwnd)
		return nil, u.failed
	}
	return u, nil
}

func fitDPI(dpi, width, height int) int {
	return max(72, min(dpi, width*96/panelWidth, height*96/panelHeight))
}

func main() {
	runtime.LockOSThread()
	u, err := newWindow(addresses(), false)
	if err != nil {
		message(0, err.Error(), 16)
		return
	}
	stopped := update.ResumeStopped()
	if len(u.ips) > 0 && !stopped {
		err = u.start()
	}
	u.refresh()
	user.NewProc("ShowWindow").Call(u.hwnd, 5)
	update.Ready(buildVersion, err == nil)
	watchDesktop()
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
