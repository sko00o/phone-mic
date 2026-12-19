//go:build darwin || windows

package update

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

// Run a second copy of this test binary, so Windows locks exactly the same
// files as a live receiver. Neither copy opens the microphone or a window.
func TestMain(m *testing.M) {
	if os.Getenv("PM_TEST_CHILD") == "1" && os.Getenv(receiptKey) != "" {
		path, _ := os.Executable()
		work := receiptDir(path, os.Getenv(receiptKey))
		Ready("2.1.0", os.Getenv("PM_TEST_FAIL") != "1" && ResumeStopped())
		for i := 0; i < 150; i++ {
			if _, err := os.Stat(work); os.IsNotExist(err) {
				os.Exit(0)
			}
			time.Sleep(60 * time.Millisecond)
		}
		os.Exit(2)
	}
	os.Exit(m.Run())
}

func TestExecutableHandoff(t *testing.T) {
	if os.Getenv("PM_TEST_CHILD") == "1" {
		exe, _ := os.Executable()
		dir := filepath.Dir(exe)
		token := os.Getenv("PM_TEST_TOKEN")
		work := receiptDir(exe, token)
		next := "next"
		if runtime.GOOS == "darwin" {
			dir = filepath.Dir(filepath.Dir(dir))
			next += ".app"
		}
		if work == "" || !plain(filepath.Join(work, "test-only"), false) {
			t.Fatal("missing test fixture")
		}
		if err := os.Remove(filepath.Join(work, "test-only")); err != nil {
			t.Fatal(err)
		}
		p := &Plan{dir: dir, work: work, token: token, version: "2.1.0", next: filepath.Join(work, next), files: windowsFiles, unlock: func() {}}
		// The fixture is a test runner without an application signature.
		err := p.apply(func() error { return p.launch(exe, true) })
		p.Close()
		if os.Getenv("PM_TEST_FAIL") == "1" {
			if !errors.Is(err, ErrStart) {
				t.Fatalf("expected rollback, got %v", err)
			}
		} else if err != nil {
			t.Fatal(err)
		}
		return
	}
	for _, fail := range []bool{false, true} {
		t.Run(fmt.Sprint("failed=", fail), func(t *testing.T) {
			exe, err := os.Executable()
			if err != nil {
				t.Fatal(err)
			}
			code, err := os.ReadFile(exe)
			if err != nil {
				t.Fatal(err)
			}
			tmp := t.TempDir()
			dir := filepath.Join(tmp, "Phone Mic")
			name := "PhoneMic.exe"
			const token = "89abcdef0123456789abcdef01234567"
			next := "next"
			if runtime.GOOS == "darwin" {
				dir += ".app"
				name = "Contents/MacOS/PhoneMic"
				next += ".app"
			}
			program := filepath.Join(dir, name)
			work := receiptDir(program, token)
			if work == "" || receiptDir(program, "../injection") != "" {
				t.Fatal("unsafe receipt path")
			}
			write := func(p string, b []byte) {
				if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(p, b, 0700); err != nil {
					t.Fatal(err)
				}
			}
			for path, v := range map[string]string{dir: "1.9.0", filepath.Join(work, next): "2.1.0"} {
				if runtime.GOOS == "windows" {
					for _, n := range windowsFiles {
						write(filepath.Join(path, n), []byte(v))
					}
				}
				write(filepath.Join(path, "VERSION"), []byte(v))
				write(filepath.Join(path, name), code)
			}
			// This marker is only needed by the subprocess, not the updater.
			write(filepath.Join(work, "test-only"), []byte("1"))
			ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, program, "-test.run=^TestExecutableHandoff$", "-test.v")
			cmd.Env = append(os.Environ(), "PM_TEST_CHILD=1", "PM_TEST_TOKEN="+token)
			if fail {
				cmd.Env = append(cmd.Env, "PM_TEST_FAIL=1")
			}
			if out, e := cmd.CombinedOutput(); e != nil {
				t.Fatalf("handoff %v %s", e, out)
			}
			want := "2.1.0"
			if fail {
				want = "1.9.0"
			}
			if err := checkVersion(dir, want); err != nil {
				t.Fatal(err)
			}
			for i := 0; i < 90; i++ {
				if _, e := os.Lstat(work); os.IsNotExist(e) {
					return
				}
				time.Sleep(75 * time.Millisecond)
			}
			paths, _ := os.ReadDir(work)
			t.Fatal("old files left after handoff", paths)
		})
	}
}
