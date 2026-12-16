package wave

import (
	"bytes"
	"errors"
	"testing"
	"unsafe"
)

const cableName = "CABLE Input (VB-Audio Virtual Cable)"

var failure = errors.New("test driver failure")

type mock struct {
	names                                     []string
	opened                                    string
	selected                                  uintptr
	prepared, unprepared, sent, reset, closed int
	failPrepare, failSend, failRelease        bool
}

func (m *mock) Count() int { return len(m.names) }
func (m *mock) Name(id uintptr) string {
	if id == 100 {
		return m.opened
	}
	return m.names[id]
}
func (m *mock) Open(id uintptr) (uintptr, error) { m.selected = id; return 100, nil }
func (m *mock) Prepare(h uintptr, b *Header) error {
	if m.failPrepare && m.prepared == 2 {
		return failure
	}
	m.prepared++
	return nil
}
func (m *mock) Send(h uintptr, b *Header) error {
	m.sent++
	b.Flags = 0
	if m.failSend {
		return failure
	}
	return nil
}
func (m *mock) Reset(h uintptr) error { m.reset++; return nil }
func (m *mock) Unprepare(h uintptr, b *Header) error {
	if m.failRelease {
		return failure
	}
	m.unprepared++
	return nil
}
func (m *mock) Close(h uintptr) error { m.closed++; return nil }

func TestNoSpeakerFallback(t *testing.T) {
	for _, name := range []string{"Speakers", "CABLE Output (VB-Audio Virtual Cable)", "CABLE Input", "Headphones (VB-Audio Virtual Cable)", "CABLE Input (other device)", ""} {
		m := &mock{names: []string{name}, opened: cableName}
		q := Queue{Backend: m}
		if q.Available() || q.Open() == nil || m.prepared > 0 {
			t.Fatal(name)
		}
	}
	m := &mock{names: []string{cableName}, opened: "Speakers"}
	q := Queue{Backend: m}
	if q.Open() == nil || m.closed != 1 || m.prepared != 0 {
		t.Fatal("hotplug guard")
	}
}
func TestStereoAndBackpressure(t *testing.T) {
	m := &mock{names: []string{"System Speakers", cableName[:31]}, opened: cableName}
	q := Queue{Backend: m}
	if !q.Available() || q.Open() != nil || m.selected != 1 || m.prepared != 4 {
		t.Fatal("cable open")
	}
	defer q.Close()
	if unsafe.Sizeof(uintptr(0)) == 8 && unsafe.Sizeof(Header{}) != 48 {
		t.Fatal("invalid WAVEHDR")
	}
	block := bytes.Repeat([]byte{42, 0x80}, Samples)
	q.Write(block[:10])
	if m.sent != 0 {
		t.Fatal("partial packet")
	}
	for i := 0; i < queueDepth; i++ {
		q.Write(block)
	}
	q.Write(make([]byte, len(block)))
	if m.sent != queueDepth || q.Played() != 0 {
		t.Fatal("unbounded queue or inaccurate counter")
	}
	for i := range q.slots {
		s := &q.slots[i]
		if s.h.Length != Samples*4 || s.h.Data == 0 || !bytes.Equal(s.pcm[:], bytes.Repeat([]byte{42, 0x80}, Samples*2)) {
			t.Fatal("PCM mapping")
		}
	}
	q.slots[0].h.Flags = headerDone
	if q.Played() != Samples || q.Played() != Samples {
		t.Fatal("wrong completion count")
	}
	q.Write(block)
	if m.sent != queueDepth+1 {
		t.Fatal("slot never recycled")
	}
	q.Reset()
	for i := range q.slots {
		b := &q.slots[i]
		if b.pending || !bytes.Equal(b.pcm[:], make([]byte, len(b.pcm))) {
			t.Fatal("data survived mute")
		}
	}
	q.Close()
	if m.closed != 1 || m.unprepared != 4 || q.slots != nil {
		t.Fatal("not released")
	}
}
func TestErrorsCloseSafely(t *testing.T) {
	m := &mock{names: []string{cableName}, opened: cableName, failPrepare: true}
	q := Queue{Backend: m}
	if q.Open() == nil || m.closed != 1 || m.unprepared != 2 {
		t.Fatal("partial open leaked")
	}
	m.failPrepare = false
	if err := q.Open(); err != nil {
		t.Fatal(err)
	}
	m.failSend = true
	q.Write(make([]byte, Samples*2))
	if q.Available() || m.sent != 1 {
		t.Fatal("write failure not surfaced")
	}
	m.failRelease = true
	q.Close()
	if q.slots == nil || q.Open() == nil {
		t.Fatal("unprepared audio buffer lost")
	}
	m.failRelease = false
	q.Close()
	if m.unprepared != 6 || q.slots != nil {
		t.Fatal("close retry")
	}
}
