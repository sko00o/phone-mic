//go:build windows || darwin

package update

import (
	"encoding/hex"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const (
	receiptKey = "PHONE_MIC_UPDATE_RECEIPT"
	stoppedKey = "PHONE_MIC_UPDATE_STOPPED"
)

func ResumeStopped() bool { return os.Getenv(receiptKey) != "" && os.Getenv(stoppedKey) == "1" }

// A new copy has to initialize its own window and receiver before the parent
// commits. Running a process successfully is insufficient to confirm startup.
func (p *Plan) Relaunch(stopped bool) error {
	exe, err := os.Executable()
	if err != nil {
		p.Close()
		return err
	}
	return p.Apply(func() error {
		return p.launch(exe, stopped)
	})
}

func (p *Plan) launch(exe string, stopped bool) error {
	if err := os.WriteFile(filepath.Join(p.work, "pending"), []byte(p.version), 0600); err != nil {
		return err
	}
	cmd := exec.Command(exe)
	prepareChild(cmd)
	flag := "0"
	if stopped {
		flag = "1"
	}
	cmd.Dir = filepath.Dir(p.dir)
	cmd.Env = append(os.Environ(), receiptKey+"="+p.token, stoppedKey+"="+flag)
	if err := cmd.Start(); err != nil {
		return ErrStart
	}
	exited := make(chan struct{})
	go func() { _ = cmd.Wait(); close(exited) }()
	timeout := time.NewTimer(20 * time.Second)
	defer timeout.Stop()
	tick := time.NewTicker(100 * time.Millisecond)
	defer tick.Stop()
	stop := func() error {
		_ = cmd.Process.Kill()
		select {
		case <-exited:
			return ErrStart
		case <-time.After(4 * time.Second):
			return ErrRestore
		}
	}
	for {
		select {
		case <-exited:
			return ErrStart
		case <-timeout.C:
			return stop()
		case <-tick.C:
			b, err := os.ReadFile(filepath.Join(p.work, "ready"))
			if err == nil && string(b) == p.version {
				if runtime.GOOS == "windows" {
					if os.WriteFile(filepath.Join(p.work, "committed"), []byte(p.version), 0600) != nil {
						return stop()
					}
				}
				return nil
			}
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			if err != nil || len(b) > 0 {
				return stop()
			}
		}
	}
}

func receiptDir(exe, token string) string {
	if len(token) != 32 {
		return ""
	}
	if _, err := hex.DecodeString(token); err != nil {
		return ""
	}
	dir := filepath.Dir(exe)
	if runtime.GOOS == "darwin" {
		dir = filepath.Dir(filepath.Dir(dir))
		if !strings.HasSuffix(dir, ".app") {
			return ""
		}
		dir = filepath.Dir(dir)
	}
	return filepath.Join(dir, prefix+token)
}

func Ready(current string, ok bool) {
	token := os.Getenv(receiptKey)
	_ = os.Unsetenv(receiptKey)
	_ = os.Unsetenv(stoppedKey)
	if token == "" {
		return
	}
	exe, err := os.Executable()
	if err != nil {
		return
	}
	work := receiptDir(exe, token)
	if work == "" || !plain(work, true) {
		return
	}
	pending, err := os.ReadFile(filepath.Join(work, "pending"))
	if err != nil || string(pending) != current {
		return
	}
	value := current
	if !ok {
		value = "failed"
	}
	f, err := os.OpenFile(filepath.Join(work, "ready"), os.O_WRONLY|os.O_EXCL|os.O_CREATE, 0600)
	if err != nil {
		return
	}
	_, err = f.WriteString(value)
	if f.Close() != nil || err != nil || !ok {
		return
	}
	if runtime.GOOS == "windows" {
		go reapWindows(work, current)
	}
}

// Remove only previously managed files. The running .exe is the last file
// Windows unlocks. Never clean a directory named by a path from an environment.
func reapWindows(work, current string) {
	for i := 0; i < 160; i++ {
		time.Sleep(250 * time.Millisecond)
		root, err := os.OpenRoot(work)
		if err != nil {
			return
		}
		b, err := root.ReadFile("committed")
		if err != nil || string(b) != current {
			root.Close()
			continue
		}
		for _, n := range windowsFiles {
			_ = root.Remove(filepath.Join("previous", n))
		}
		_ = root.Remove("previous/licenses")
		_ = root.Remove("next/licenses")
		_ = root.Remove("next")
		if _, err = root.Lstat("previous/PhoneMic.exe"); os.IsNotExist(err) {
			for _, n := range []string{"previous", "pending", "ready", "committed"} {
				_ = root.Remove(n)
			}
			root.Close()
			_ = os.Remove(work)
			return
		}
		root.Close()
	}
}
