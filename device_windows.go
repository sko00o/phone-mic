package main

import "local/phonemic/internal/wave"

type winSink struct{ queue wave.Queue }

func (d *winSink) open(_ bool) int {
	if d.queue.Open() != nil {
		return 1
	}
	return 0
}
func (d *winSink) reset()          { d.queue.Reset() }
func (d *winSink) write(b []byte)  { d.queue.Write(b) }
func (d *winSink) close()          { d.queue.Close() }
func (d *winSink) played() uint64  { return d.queue.Played() }
func (d *winSink) available() bool { return d.queue.Available() }

// Recording endpoints are chosen by the user, never changed by this process.
func (d *winSink) isDefault() bool { return false }
