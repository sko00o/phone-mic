package main

/*
#cgo LDFLAGS: -framework CoreAudio -framework CoreFoundation
#include "audio.h"
#include <stdlib.h>
*/
import "C"
import (
	"encoding/json"
	"sync"
	"unsafe"
)

type audioSink struct{}

func (audioSink) open(selectInput bool) int {
	var b C.int
	if selectInput {
		b = 1
	}
	return int(C.pm_open(b))
}
func (audioSink) close()          { C.pm_close() }
func (audioSink) write(p []byte)  { C.pm_write(unsafe.Pointer(&p[0]), C.int(len(p)/2)) }
func (audioSink) reset()          { C.pm_reset() }
func (audioSink) played() uint64  { return uint64(C.pm_played()) }
func (audioSink) available() bool { return C.pm_device() != 0 }
func (audioSink) isDefault() bool { return C.pm_default() != 0 }

var shared struct {
	sync.Mutex
	s   *server
	err string
}

//export PMStart
func PMStart(path, ip *C.char, autoInput C.int) {
	shared.Lock()
	defer shared.Unlock()
	if shared.s != nil {
		shared.s.stop()
		shared.s = nil
	}
	shared.err = ""
	s, err := launch(C.GoString(path), C.GoString(ip), autoInput != 0, audioSink{})
	if err != nil {
		shared.err = err.Error()
		return
	}
	shared.s = s
}

//export PMStop
func PMStop() {
	shared.Lock()
	defer shared.Unlock()
	if shared.s != nil {
		shared.s.stop()
		shared.s = nil
	}
	shared.err = ""
}

//export PMRotate
func PMRotate() {
	shared.Lock()
	defer shared.Unlock()
	if shared.s != nil {
		shared.s.rotate()
	}
}

//export PMStatus
func PMStatus() *C.char {
	shared.Lock()
	defer shared.Unlock()
	var state stateView
	if shared.s != nil {
		state = shared.s.status()
	} else {
		state.Error = shared.err
		state.Driver = audioSink{}.available()
		state.Default = audioSink{}.isDefault()
	}
	b, _ := json.Marshal(state)
	return C.CString(string(b))
}

//export PMAddresses
func PMAddresses() *C.char {
	b, _ := json.Marshal(addresses())
	return C.CString(string(b))
}
func main() {}
