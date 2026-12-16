package main

import (
	"bufio"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
)

// The only audio transport is an unnamed local, message-oriented socket.
// PipeWire owns the input clock. No speaker node or hardware input is used.
type deviceState struct {
	Node                          uint32
	Reading                       int
	Epoch, Accepted, Played, Lost uint64
	Update                        time.Time
}
type linuxSource struct {
	conn            net.Conn
	state           atomic.Pointer[deviceState]
	isSourceDefault atomic.Bool
	epoch           atomic.Uint64
	failed          chan error
}

func (d *linuxSource) fail(e error) {
	select {
	case d.failed <- e:
	default:
	}
}
func (d *linuxSource) monitor() {
	b := make([]byte, 256)
	for {
		d.conn.SetReadDeadline(time.Now().Add(6 * time.Second))
		n, err := d.conn.Read(b)
		if err != nil {
			d.fail(fmt.Errorf("audio monitor: %w", err))
			return
		}
		v := &deviceState{Update: time.Now()}
		if _, err := fmt.Sscanf(string(b[:n]), "%d %d %d %d %d %d", &v.Node, &v.Reading, &v.Epoch, &v.Accepted, &v.Played, &v.Lost); err != nil {
			d.fail(fmt.Errorf("audio status: %w", err))
			return
		}
		d.state.Store(v)
	}
}
func (d *linuxSource) monitorDefault(ctx context.Context) {
	for ctx.Err() == nil {
		cmd := exec.CommandContext(ctx, "/usr/bin/stdbuf", "-oL", "/usr/bin/pw-metadata", "-n", "default", "-m")
		if reader, e := cmd.StdoutPipe(); e == nil && cmd.Start() == nil {
			lines := bufio.NewScanner(reader)
			for lines.Scan() {
				line := lines.Text()
				if strings.Contains(line, "key:'default.audio.source'") {
					d.isSourceDefault.Store(strings.Contains(line, "\"phone_mic\""))
				}
			}
			cmd.Wait()
		}
		d.isSourceDefault.Store(false)
		select {
		case <-ctx.Done():
			return
		case <-time.After(5 * time.Second):
		}
	}
}
func startSource(ctx context.Context) (*linuxSource, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	fds, err := syscall.Socketpair(syscall.AF_UNIX, syscall.SOCK_SEQPACKET|syscall.SOCK_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	parent := os.NewFile(uintptr(fds[0]), "audio-status")
	child := os.NewFile(uintptr(fds[1]), "audio-source")
	defer parent.Close()
	defer child.Close()
	conn, err := net.FileConn(parent)
	if err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(ctx, filepath.Join(filepath.Dir(exe), "phone-mic-source"))
	cmd.ExtraFiles = []*os.File{child}
	cmd.Stderr = os.Stderr
	if err = cmd.Start(); err != nil {
		conn.Close()
		return nil, err
	}
	d := &linuxSource{conn: conn, failed: make(chan error, 1)}
	go func() { err := cmd.Wait(); d.fail(fmt.Errorf("PipeWire source stopped: %v", err)) }()
	go d.monitor()
	go d.monitorDefault(ctx)
	timeout := time.NewTimer(7 * time.Second)
	defer timeout.Stop()
	for !d.available() {
		select {
		case <-time.After(35 * time.Millisecond):
		case <-ctx.Done():
			conn.Close()
			return nil, ctx.Err()
		case e := <-d.failed:
			conn.Close()
			return nil, e
		case <-timeout.C:
			conn.Close()
			return nil, errors.New("PipeWire did not register phone_mic")
		}
	}
	return d, nil
}
func (d *linuxSource) send(msg []byte) bool {
	d.conn.SetWriteDeadline(time.Now().Add(60 * time.Millisecond))
	n, e := d.conn.Write(msg)
	if e != nil || n != len(msg) {
		d.fail(fmt.Errorf("audio transport: %d/%d bytes: %v", n, len(msg), e))
		return false
	}
	return true
}
func (d *linuxSource) reset() {
	var b [9]byte
	b[0] = 'R'
	binary.LittleEndian.PutUint64(b[1:], d.epoch.Load())
	d.send(b[:])
}
func (d *linuxSource) open(_ bool) int {
	if !d.available() {
		return -1
	}
	d.epoch.Add(1)
	d.reset()
	return 0
}
func (d *linuxSource) close() { d.epoch.Add(1); d.reset() }
func (d *linuxSource) write(data []byte) {
	if len(data) != frameBytes {
		return
	}
	var b [frameBytes + 1]byte
	b[0] = 'A'
	copy(b[1:], data)
	d.send(b[:])
}
func (d *linuxSource) available() bool {
	v := d.state.Load()
	return v != nil && v.Node != ^uint32(0) && time.Since(v.Update) < 3*time.Second
}
func (d *linuxSource) played() uint64 {
	if v := d.state.Load(); v != nil && v.Epoch == d.epoch.Load() {
		return v.Played
	}
	return 0
}
func (d *linuxSource) isDefault() bool { return d.isSourceDefault.Load() }
