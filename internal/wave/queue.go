// Package wave sends the receiver's PCM to an explicitly matched virtual cable.
// Calls are serialized by the receiver. WinMM marks submitted buffers as done.
package wave

import (
	"errors"
	"runtime"
	"strings"
	"sync/atomic"
	"unsafe"
)

const Samples = 1920
const headerDone = 1 // WHDR_DONE
const queueDepth = 4

// Header has the native WAVEHDR layout. Both the header and samples are held
// in pinned memory until the driver confirms they have been unprepared.
type Header struct {
	Data             uintptr
	Length, Recorded uint32
	User             uintptr
	Flags, Loops     uint32
	Next, Reserved   uintptr
}
type slot struct {
	h        Header
	pcm      [Samples * 4]byte
	pending  bool
	prepared bool
}
type API interface {
	Count() int
	Name(idOrHandle uintptr) string
	Open(id uintptr) (uintptr, error)
	Prepare(uintptr, *Header) error
	Send(uintptr, *Header) error
	Reset(uintptr) error
	Unprepare(uintptr, *Header) error
	Close(uintptr) error
}
type Queue struct {
	Backend API
	handle  uintptr
	slots   *[queueDepth]slot
	pin     runtime.Pinner
	played  uint64
	failed  bool
}

func cable(name string) bool {
	// WAVEOUTCAPSW truncates the endpoint name at MAXPNAMELEN-1.
	const full = "cable input (vb-audio virtual cable)"
	s := strings.ToLower(strings.TrimSpace(name))
	return s == full || s == full[:31]
}

func (q *Queue) device() (uintptr, bool) {
	for i, n := 0, q.Backend.Count(); i < n; i++ {
		if cable(q.Backend.Name(uintptr(i))) {
			return uintptr(i), true
		}
	}
	return 0, false
}

func (q *Queue) Available() bool {
	if q.failed {
		return false
	}
	if q.handle != 0 {
		return cable(q.Backend.Name(q.handle))
	}
	_, ok := q.device()
	return ok
}

func (q *Queue) Open() error {
	if q.handle != 0 {
		return errors.New("device still open")
	}
	q.failed = false
	id, ok := q.device()
	if !ok {
		return errors.New("VB-CABLE is unavailable")
	}
	handle, err := q.Backend.Open(id)
	if err != nil {
		return err
	}
	// Device IDs may change between enumeration and open. Never send data
	// to a newly substituted system speaker or default mapper.
	if handle == 0 || !cable(q.Backend.Name(handle)) {
		if handle != 0 {
			_ = q.Backend.Close(handle)
		}
		return errors.New("cable changed during open")
	}
	q.handle = handle
	q.played = 0
	q.slots = new([queueDepth]slot)
	q.pin.Pin(q.slots)
	for i := range q.slots {
		b := &q.slots[i]
		b.h.Data = uintptr(unsafe.Pointer(&b.pcm[0]))
		b.h.Length = uint32(len(b.pcm))
		if err := q.Backend.Prepare(handle, &b.h); err != nil {
			q.Close()
			return err
		}
		b.prepared = true
	}
	return nil
}

func (q *Queue) Played() uint64 {
	if q.slots != nil {
		for i := range q.slots {
			b := &q.slots[i]
			if b.pending && atomic.LoadUint32(&b.h.Flags)&headerDone != 0 {
				b.pending = false
				q.played += Samples
			}
		}
	}
	return q.played
}

func (q *Queue) Write(p []byte) {
	if q.slots == nil || q.failed || len(p) != Samples*2 {
		return
	}
	q.Played()
	for i := range q.slots {
		b := &q.slots[i]
		if b.pending {
			continue
		}
		for j := 0; j < len(p); j += 2 {
			b.pcm[2*j], b.pcm[2*j+1] = p[j], p[j+1]
			b.pcm[2*j+2], b.pcm[2*j+3] = p[j], p[j+1]
		}
		if err := q.Backend.Send(q.handle, &b.h); err != nil {
			q.failed = true
			q.Reset()
			return
		}
		b.pending = true
		return
	}
	// Backpressure: never grow the queue or overwrite an in-flight buffer.
}

func (q *Queue) Reset() {
	if q.slots == nil {
		return
	}
	if err := q.Backend.Reset(q.handle); err != nil {
		q.failed = true
		return
	}
	for i := range q.slots {
		b := &q.slots[i]
		b.pending = false
		clear(b.pcm[:])
	}
}
func (q *Queue) Close() {
	if q.handle == 0 {
		return
	}
	q.Reset()
	for i := range q.slots {
		b := &q.slots[i]
		if b.prepared {
			if err := q.Backend.Unprepare(q.handle, &b.h); err != nil {
				// Retain the pinned memory if the device still owns it.
				q.failed = true
				return
			}
			b.prepared = false
		}
	}
	if err := q.Backend.Close(q.handle); err != nil {
		q.failed = true
		return
	}
	q.pin.Unpin()
	q.slots = nil
	q.handle = 0
	q.failed = false
}
