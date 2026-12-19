package update

import (
	"context"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

// Keep the new receiver in its own session if the original app was
// launched by a terminal or a short-lived installer.
func prepareChild(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true} }

func plist(dir, key string) string {
	b, err := exec.Command("/usr/bin/plutil", "-extract", key, "raw", filepath.Join(dir, "Contents", "Info.plist")).Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

func macApp(dir, version string) bool {
	if !plain(dir, true) || !plain(filepath.Join(dir, "Contents/MacOS/PhoneMic"), false) ||
		plist(dir, "CFBundleIdentifier") != "local.phonemic.receiver" ||
		plist(dir, "CFBundleShortVersionString") != version {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	return exec.CommandContext(ctx, "/usr/bin/codesign", "--verify", "--deep", "--strict", dir).Run() == nil
}

func location(exe, current string) (string, error) {
	dir := filepath.Dir(filepath.Dir(filepath.Dir(exe)))
	if !strings.HasSuffix(dir, ".app") || filepath.Join(dir, "Contents/MacOS/PhoneMic") != exe ||
		strings.Contains(dir, "/AppTranslocation/") || !macApp(dir, current) {
		return "", ErrLocation
	}
	return dir, nil
}

func validate(p *Plan, current string) error {
	if !macApp(p.dir, current) {
		return ErrChanged
	}
	if !macApp(p.next, p.version) {
		return ErrInvalid
	}
	return nil
}

// Exchange whole bundles in one filesystem operation. Both paths are local
// and on the same volume, and the old bundle stays usable until handoff.
func (p *Plan) apply(ready func() error) error {
	exchange := func() error { return unix.RenamexNp(p.dir, p.next, unix.RENAME_SWAP) }
	if err := exchange(); err != nil {
		return err
	}
	if err := ready(); err != nil {
		if exchange() != nil {
			p.keep = true
			return ErrRestore
		}
		return err
	}
	return nil
}
