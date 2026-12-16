package wave

import (
	"testing"
	"unsafe"
)

func TestNativeInterface(t *testing.T) {
	if unsafe.Sizeof(waveCaps{}) != 84 || unsafe.Offsetof(waveFormat{}.Extra) != 16 {
		t.Fatal("WinMM ABI mismatch")
	}
	for _, proc := range []string{"waveOutOpen", "waveOutPrepareHeader", "waveOutWrite", "waveOutReset", "waveOutUnprepareHeader", "waveOutClose"} {
		if err := dll.NewProc(proc).Find(); err != nil {
			t.Fatal(err)
		}
	}
	api := WinMM{}
	t.Log("WinMM render endpoints", api.Count())
	q := Queue{Backend: api}
	// CI has no signed virtual cable. Never send a signal to a real endpoint.
	if !q.Available() && q.Open() == nil {
		q.Close()
		t.Fatal("non-cable fallback")
	}
}
