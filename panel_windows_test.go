package main

import (
	"runtime"
	"testing"
	"unsafe"
)

// No firewall exception, desktop capture, real microphone or cable is needed.
func TestWindowsNativeWindow(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if unsafe.Sizeof(windowClass{}) != 80 || unsafe.Sizeof(windowMessage{}) != 48 || unsafe.Sizeof(paintData{}) != 72 {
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
	old := s.status().URL
	sendMessage.Call(ui.hwnd, wmCommand, idRotate, 0)
	if old == s.status().URL {
		t.Fatal("rotation did not change link")
	}
	sendMessage.Call(ui.hwnd, wmCommand, idToggle, 0)
	if ui.srv != nil || ui.code != nil {
		t.Fatal("window left the receiver running")
	}
}
