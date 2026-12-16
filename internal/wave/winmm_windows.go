package wave

import (
	"fmt"
	"golang.org/x/sys/windows"
	"unsafe"
)

var (
	dll         = windows.NewLazySystemDLL("winmm.dll")
	count       = dll.NewProc("waveOutGetNumDevs")
	getCaps     = dll.NewProc("waveOutGetDevCapsW")
	open        = dll.NewProc("waveOutOpen")
	prepare     = dll.NewProc("waveOutPrepareHeader")
	send        = dll.NewProc("waveOutWrite")
	reset       = dll.NewProc("waveOutReset")
	unprepare   = dll.NewProc("waveOutUnprepareHeader")
	closeDevice = dll.NewProc("waveOutClose")
)

type WinMM struct{}
type waveCaps struct {
	Manufacturer, Product uint16
	Version               uint32
	Name                  [32]uint16
	Formats               uint32
	Channels, Reserved    uint16
	Support               uint32
}
type waveFormat struct {
	Tag, Channels          uint16
	Rate, BytesPerSecond   uint32
	Alignment, Bits, Extra uint16
}

func check(status uintptr) error {
	if status != 0 {
		return fmt.Errorf("WinMM error %d", status)
	}
	return nil
}
func (WinMM) Count() int {
	n, _, _ := count.Call()
	return int(n)
}
func (WinMM) Name(id uintptr) string {
	var c waveCaps
	r, _, _ := getCaps.Call(id, uintptr(unsafe.Pointer(&c)), unsafe.Sizeof(c))
	if r != 0 {
		return ""
	}
	return windows.UTF16ToString(c.Name[:])
}
func (WinMM) Open(id uintptr) (uintptr, error) {
	var handle uintptr
	format := waveFormat{Tag: 1, Channels: 2, Rate: 48000, BytesPerSecond: 192000, Alignment: 4, Bits: 16}
	r, _, _ := open.Call(uintptr(unsafe.Pointer(&handle)), id, uintptr(unsafe.Pointer(&format)), 0, 0, 0)
	return handle, check(r)
}
func (WinMM) Prepare(h uintptr, b *Header) error {
	r, _, _ := prepare.Call(h, uintptr(unsafe.Pointer(b)), unsafe.Sizeof(*b))
	return check(r)
}
func (WinMM) Send(h uintptr, b *Header) error {
	r, _, _ := send.Call(h, uintptr(unsafe.Pointer(b)), unsafe.Sizeof(*b))
	return check(r)
}
func (WinMM) Reset(h uintptr) error { r, _, _ := reset.Call(h); return check(r) }
func (WinMM) Unprepare(h uintptr, b *Header) error {
	r, _, _ := unprepare.Call(h, uintptr(unsafe.Pointer(b)), unsafe.Sizeof(*b))
	return check(r)
}
func (WinMM) Close(h uintptr) error { r, _, _ := closeDevice.Call(h); return check(r) }
