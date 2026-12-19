package main

import (
	"runtime"
	"strings"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

// No firewall exception, desktop capture, real microphone or cable is needed.
func TestWindowsNativeWindow(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if unsafe.Sizeof(windowClass{}) != 80 || unsafe.Sizeof(windowMessage{}) != 48 || unsafe.Sizeof(paintData{}) != 72 || unsafe.Sizeof(drawItem{}) != 64 {
		t.Fatal("bad Win32 ABI")
	}
	ui, err := newWindow([]endpoint{{"127.0.0.1", "loopback"}}, true)
	if err != nil {
		t.Fatal(err)
	}
	defer user.NewProc("DestroyWindow").Call(ui.hwnd)
	ui.refresh()
	s, err := launch(t.TempDir(), "127.0.0.1", false, &fakeSink{})
	if err != nil {
		t.Fatal(err)
	}
	defer s.stop()
	ui.srv = s
	ui.refresh()
	if len(ui.code) < 21 {
		t.Fatal("empty QR")
	}
	if strings.Contains(ui.link.value, "#") || !strings.HasPrefix(ui.link.value, "https://127.0.0.1:") {
		t.Fatal("the visible network address must not include the private key")
	}
	if enabled, _, _ := user.NewProc("IsWindowEnabled").Call(ui.net.h); enabled != 0 {
		t.Fatal("cannot change adapters while receiving")
	}
	old := s.status().URL
	sendMessage.Call(ui.hwnd, wmCommand, idRotate, 0)
	if old == s.status().URL {
		t.Fatal("rotation did not change link")
	}
	sendMessage.Call(ui.hwnd, wmCommand, idToggle, 0)
	if ui.srv != nil || ui.code != nil {
		t.Fatal("window left the receiver running")
	}
	if enabled, _, _ := user.NewProc("IsWindowEnabled").Call(ui.net.h); enabled == 0 {
		t.Fatal("network selection was not restored")
	}
}

func TestWindowsPresentation(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	old := chinese
	defer func() { chinese = old }()
	for _, zh := range []bool{true, false} {
		chinese = zh
		u, err := newWindow(nil, true)
		if err != nil {
			t.Fatal(err)
		}
		u.refresh()
		if receiverIcon == 0 || u.net.value == "" || u.bars != 0 {
			t.Fatal("missing offline content")
		}
		v := stateView{Active: true, Frames: 48000, Level: 0.125, AudioError: 1}
		u.present(true, v)
		if u.bars != 36 || !u.driver.warning || !strings.Contains(u.driver.value, ui("仅测音量", "Meter only")) || !strings.Contains(u.routeTitle.value, "VB-CABLE") {
			t.Fatal("phone audio without a cable must show a working meter and a warning")
		}
		// The native label stays readable by accessibility tools after custom paint.
		var buf [128]uint16
		user.NewProc("GetWindowTextW").Call(u.driver.h, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
		if windows.UTF16ToString(buf[:]) != u.driver.value {
			t.Fatal("inaccessible driver status")
		}
		v.Driver = true
		u.present(true, v)
		if !u.driver.warning || !strings.Contains(u.driver.value, ui("重新传音", "Restart the stream")) {
			t.Fatal("detected driver with an open error should suggest reconnecting")
		}
		v.Routing, v.AudioError = true, 0
		u.present(true, v)
		if u.driver.warning || !strings.Contains(u.routeTitle.value, "CABLE Output") || u.status.value != ui("正在传音", "Streaming") {
			t.Fatal("missing microphone selection or live status")
		}
		v.Muted = true
		u.present(true, v)
		if !u.status.warning || u.bars != 0 || u.status.value != ui("手机已静音", "Phone muted") {
			t.Fatal("muted meter must clear immediately")
		}
		v.Muted = false
		v.Error = "offline"
		u.present(true, v)
		if u.bars != 0 || !u.status.warning || u.status.value != ui("接收中断", "Receiver offline") {
			t.Fatal("disconnect must clear the meter and warn")
		}
		u.refresh()
		if u.bars != 0 || u.driver.warning || u.rotate.warning {
			t.Fatal("old stream state leaked into stopped panel")
		}
		user.NewProc("DestroyWindow").Call(u.hwnd)
	}
}

func TestWindowsPanelScale(t *testing.T) {
	for _, dpi := range []int{96, 120, 144, 192} {
		if fitDPI(dpi, 1920, 1080) != dpi {
			t.Fatal("unexpected shrink on a large display")
		}
		u := winPanel{dpi: fitDPI(dpi, 1008, 729)}
		if u.px(panelWidth) > 1008 || u.px(panelHeight) > 729 {
			t.Fatal("controls outside a small work area")
		}
	}
}
