//go:build darwin || linux

package update

import (
	"os"
	"syscall"
)

func lock(dir string) (func(), error) {
	f, err := os.Open(dir)
	if err != nil {
		return nil, ErrLocation
	}
	if syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) != nil {
		f.Close()
		return nil, ErrBusy
	}
	return func() { f.Close() }, nil
}
