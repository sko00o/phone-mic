package main

import (
	"encoding/binary"
	"math"
	"os"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"local/phonemic/internal/wave"
)

// The field check is opt-in. Open only the named VB-CABLE recording endpoint
// and recheck the opened handle before starting it. Do not use a device mapper.
func TestWindowsCableLoopback(t *testing.T) {
	if os.Getenv("PHONE_MIC_VB_CABLE_TEST") != "1" {
		t.Skip("opt-in cable loopback")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	u, err := newWindow([]endpoint{{"127.0.0.1", "loopback"}}, true)
	if err != nil {
		t.Fatal(err)
	}
	defer user.NewProc("DestroyWindow").Call(u.hwnd)
	s, err := launch(t.TempDir(), "127.0.0.1", false, speaker)
	if err != nil {
		t.Fatal(err)
	}
	u.srv = s
	defer u.stop()
	u.refresh()
	v := s.status()
	if !v.Driver {
		t.Fatal("standard CABLE Input not detected")
	}

	post := receiverClient(t, s)
	origin := "https://" + s.host
	key := post("/pair", v.PIN, origin, "", nil, 200)["key"].(string)
	stopCapture := captureCableOutput(t)
	start := post("/start", key, origin, "", nil, 200)
	if start["driver"] != true {
		t.Fatal("CABLE Input could not be opened")
	}
	session := start["session"].(string)
	time.Sleep(180 * time.Millisecond)
	seq := 0
	tone := func(hz float64) {
		buf := make([]byte, frameBytes)
		for i := 0; i < len(buf)/2; i++ {
			a := int16(4096 * math.Sin(2*math.Pi*hz*float64(i)/48000))
			binary.LittleEndian.PutUint16(buf[2*i:], uint16(a))
		}
		delta := time.Now()
		for i := 0; i < 20; i++ {
			post("/audio", session, origin, strconv.Itoa(seq), buf, 204)
			seq++
			delta = delta.Add(40 * time.Millisecond)
			time.Sleep(time.Until(delta))
		}
		st := s.status()
		u.tick()
		t.Logf("test tone %.0f Hz, accepted=%d played=%d routed=%t, meter=%d/%d", hz, st.Frames, st.Played, st.Routing, u.bars, meterBars)
		if !st.Routing || st.Played == 0 || u.bars == 0 || u.driver.warning {
			t.Fatal("virtual routing failed")
		}
	}
	tone(500)
	post("/mute", session, origin, strconv.Itoa(seq), nil, 204)
	u.tick()
	if u.bars != 0 || !s.status().Muted {
		t.Fatal("mute failed")
	}
	time.Sleep(420 * time.Millisecond)
	post("/resume", session, origin, strconv.Itoa(seq), nil, 204)
	tone(800)
	post("/stop", session, origin, "", nil, 204)
	u.tick()
	if s.status().Active || u.bars != 0 {
		t.Fatal("stop failed")
	}
	time.Sleep(330 * time.Millisecond)
	checkCableTones(t, stopCapture())
}

// Capture a bounded buffer from the standard recording device only. The PCM
// never leaves this process. Reset before unpreparing and releasing the memory.
func captureCableOutput(t *testing.T) func() []byte {
	t.Helper()
	mm := windows.NewLazySystemDLL("winmm.dll")
	call := func(name string, args ...uintptr) {
		t.Helper()
		n, _, _ := mm.NewProc(name).Call(args...)
		if n != 0 {
			t.Fatalf("%s failed, MMRESULT %d", name, n)
		}
	}
	match := func(id uintptr) bool {
		var caps struct {
			Manufacturer, Product uint16
			Version               uint32
			Name                  [32]uint16
			Formats               uint32
			Channels, Reserved    uint16
		}
		n, _, _ := mm.NewProc("waveInGetDevCapsW").Call(id, uintptr(unsafe.Pointer(&caps)), unsafe.Sizeof(caps))
		name := strings.ToLower(strings.TrimSpace(windows.UTF16ToString(caps.Name[:])))
		const wanted = "cable output (vb-audio virtual cable)"
		return n == 0 && (name == wanted || name == strings.TrimSpace(wanted[:31]))
	}
	count, _, _ := mm.NewProc("waveInGetNumDevs").Call()
	var found []uintptr
	for i := uintptr(0); i < count; i++ {
		if match(i) {
			found = append(found, i)
		}
	}
	if len(found) != 1 {
		t.Fatalf("expected one standard VB-CABLE recording endpoint, found %d", len(found))
	}
	var h uintptr
	format := struct {
		Tag, Channels        uint16
		Rate, BytesPerSecond uint32
		Align, Bits, Extra   uint16
	}{1, 2, 48000, 192000, 4, 16, 0}
	if code, _, _ := mm.NewProc("waveInOpen").Call(uintptr(unsafe.Pointer(&h)), found[0], uintptr(unsafe.Pointer(&format)), 0, 0, 0); code != 0 {
		t.Fatalf("waveInOpen failed, MMRESULT %d", code)
	}
	t.Cleanup(func() { call("waveInClose", h) })
	if h == 0 || !match(h) {
		t.Fatal("recording endpoint changed")
	}
	data := make([]byte, 4*192000)
	t.Cleanup(func() { clear(data) })
	hdr := &wave.Header{Data: uintptr(unsafe.Pointer(&data[0])), Length: uint32(len(data))}
	var pinned runtime.Pinner
	pinned.Pin(&data[0])
	pinned.Pin(hdr)
	t.Cleanup(pinned.Unpin)
	call("waveInPrepareHeader", h, uintptr(unsafe.Pointer(hdr)), unsafe.Sizeof(*hdr))
	t.Cleanup(func() { call("waveInUnprepareHeader", h, uintptr(unsafe.Pointer(hdr)), unsafe.Sizeof(*hdr)) })
	call("waveInAddBuffer", h, uintptr(unsafe.Pointer(hdr)), unsafe.Sizeof(*hdr))
	t.Cleanup(func() { call("waveInReset", h) })
	call("waveInStart", h)
	return func() []byte {
		call("waveInStop", h)
		call("waveInReset", h)
		return data[:hdr.Recorded]
	}
}

func checkCableTones(t *testing.T, data []byte) {
	t.Helper()
	// Only frequency scores leave this test process. Never save microphone samples.
	const step = 2400
	var hits [2]int
	first, end, gap := false, false, 0
	for offset := 0; offset+step*4 <= len(data); offset += step * 4 {
		score := func(hz float64) float64 {
			var si, co float64
			for j := 0; j < step; j++ {
				x := float64(int16(binary.LittleEndian.Uint16(data[offset+4*j:])))
				a, b := math.Sincos(2 * math.Pi * hz * float64(j) / 48000)
				si += x * a
				co += x * b
			}
			return 2 * math.Hypot(si, co) / step
		}
		a, b, noise := score(500), score(800), score(1400)
		if a > 100 && a > 5*(b+noise) {
			hits[0]++
			first = true
		}
		if b > 100 && b > 5*(a+noise) {
			hits[1]++
			end = true
		}
		if first && !end && a < 65 && b < 65 {
			gap++
		}
	}
	t.Logf("CABLE Output: %d ms, matched 500Hz=%d ms, 800Hz=%d ms, muted gap=%d ms", len(data)/192, hits[0]*50, hits[1]*50, gap*50)
	if hits[0] < 6 || hits[1] < 6 || gap < 2 {
		t.Fatal("recording did not reproduce the two tones with a muted interval")
	}
}
