package update

import (
	"context"
	"debug/elf"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

func location(exe, current string) (string, error) {
	home, err := os.UserHomeDir()
	dir := filepath.Join(home, ".local", "lib", "phone-mic")
	if err != nil || os.Geteuid() == 0 || exe != filepath.Join(dir, "phone-mic") || !plain(exe, false) || !plain(dir, true) {
		return "", ErrLocation
	}
	if err := checkVersion(dir, current); err != nil {
		return "", err
	}
	return dir, nil
}
func validate(p *Plan, current string) error {
	for _, item := range []string{"phone-mic", "phone-mic-source"} {
		f, err := elf.Open(filepath.Join(p.next, item))
		if err != nil {
			return ErrInvalid
		}
		f.Close()
		if f.Class != elf.ELFCLASS64 || f.Machine != elf.EM_X86_64 {
			return ErrInvalid
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, filepath.Join(p.next, "phone-mic"), "version").Output()
	if err != nil || versionFile(out, p.version) != nil {
		return ErrInvalid
	}
	if panel := filepath.Join(p.next, "panel.py"); plain(panel, false) {
		const check = "import sys; compile(open(sys.argv[1], 'rb').read(), sys.argv[1], 'exec')"
		if exec.CommandContext(ctx, "/usr/bin/python3", "-I", "-B", "-c", check, panel).Run() != nil {
			return ErrInvalid
		}
	}
	return checkVersion(p.dir, current)
}
func (p *Plan) apply(ready func() error) error { return p.replaceFiles(ready) }
