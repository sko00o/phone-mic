package update

import (
	"debug/pe"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
)

// A Windows GUI process already lives independently of its parent's terminal.
func prepareChild(*exec.Cmd) {}

func lock(string) (func(), error) {
	name, _ := windows.UTF16PtrFromString("Local\\PhoneMicReleaseUpdate")
	h, err := windows.CreateMutex(nil, false, name)
	if err != nil {
		if h != 0 {
			windows.CloseHandle(h)
		}
		return nil, ErrBusy
	}
	return func() { windows.CloseHandle(h) }, nil
}
func location(exe, current string) (string, error) {
	dir := filepath.Dir(exe)
	if !strings.EqualFold(filepath.Base(exe), "PhoneMic.exe") || !plain(exe, false) || !plain(dir, true) || strings.HasPrefix(dir, "\\\\") {
		return "", ErrLocation
	}
	if info, err := os.Lstat(dir); err != nil || !info.IsDir() {
		return "", ErrLocation
	}
	if err := checkVersion(dir, current); err != nil {
		return "", err
	}
	return dir, nil
}

func validate(p *Plan, current string) error {
	f, err := pe.Open(filepath.Join(p.next, "PhoneMic.exe"))
	if err != nil {
		return ErrInvalid
	}
	defer f.Close()
	h, ok := f.OptionalHeader.(*pe.OptionalHeader64)
	if !ok || h.Subsystem != pe.IMAGE_SUBSYSTEM_WINDOWS_GUI || f.Machine != pe.IMAGE_FILE_MACHINE_AMD64 {
		return ErrInvalid
	}
	return checkVersion(p.dir, current)
}

func (p *Plan) apply(ready func() error) error {
	if err := p.replaceFiles(ready); err != nil {
		return err
	}
	// Windows keeps the previous executable mapped until this process exits.
	// The new process reaps that single file after it has acknowledged startup.
	p.keep = true
	return nil
}
