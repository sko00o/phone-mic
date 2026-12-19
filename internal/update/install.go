package update

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
)

const prefix = ".phone-mic-update-"

// Plan is private to this process. No arguments, downloaded scripts, or manifest
// fields can choose a replacement target or a cleanup directory.
type Plan struct {
	dir, work, next, token, version, current string
	files                                    []string
	unlock                                   func()
	keep                                     bool
}

func plain(p string, dir bool) bool {
	s, err := os.Lstat(p)
	return err == nil && s.Mode()&os.ModeSymlink == 0 && ((dir && s.IsDir()) || (!dir && s.Mode().IsRegular()))
}

func Prepare(ctx context.Context, current, wanted string) (*Plan, error) {
	if !supported() || !Newer(wanted, current) {
		return nil, ErrInvalid
	}
	exe, err := os.Executable()
	if err != nil {
		return nil, ErrLocation
	}
	dir, err := location(exe, current)
	if err != nil {
		return nil, err
	}
	c := official()
	rel, err := c.latest(ctx)
	if err != nil {
		return nil, err
	}
	if rel.Version != wanted {
		return nil, ErrChanged
	}
	return c.prepare(ctx, dir, current, rel)
}

func (c client) prepare(ctx context.Context, dir, current string, r Release) (plan *Plan, err error) {
	if !Newer(r.Version, current) || !plain(dir, true) {
		return nil, ErrInvalid
	}
	base := dir
	if runtime.GOOS == "darwin" {
		base = filepath.Dir(dir)
	}
	unlock, err := lock(base)
	if err != nil {
		return nil, err
	}
	var id [16]byte
	rand.Read(id[:])
	token := hex.EncodeToString(id[:])
	w := filepath.Join(base, prefix+token)
	if os.Mkdir(w, 0700) != nil {
		unlock()
		return nil, ErrLocation
	}
	p := &Plan{dir: dir, current: current, work: w, next: filepath.Join(w, "next"), version: r.Version, token: token, unlock: unlock}
	defer func() {
		if err != nil {
			p.Close()
		}
	}()
	if runtime.GOOS == "darwin" {
		p.next += ".app"
	}
	if err = os.Mkdir(p.next, 0755); err != nil {
		return nil, err
	}
	arch := filepath.Join(w, "package")
	f, err := os.OpenFile(arch, os.O_EXCL|os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if err = c.download(ctx, r, runtime.GOOS, f); err != nil {
		return nil, err
	}
	panel := runtime.GOOS == "linux" && plain(filepath.Join(dir, "panel.py"), false)
	if err = unpack(f, p.next, runtime.GOOS, r.Version, panel); err != nil {
		return nil, err
	}
	if err = f.Close(); err != nil {
		return nil, err
	}
	if err = os.Remove(arch); err != nil {
		return nil, err
	}
	if runtime.GOOS == "linux" {
		p.files = slices.Clone(linuxCore)
		if panel {
			p.files = append(p.files, linuxPanel...)
		}
	} else if runtime.GOOS == "windows" {
		p.files = slices.Clone(windowsFiles)
	}
	if err = validate(p, current); err != nil {
		return nil, err
	}
	return p, nil
}

// Close discards only a transaction we created. On a failed rollback, keep
// the backup for recovery rather than silently deleting the last good copy.
func (p *Plan) Close() {
	if p.unlock == nil {
		return
	}
	if !p.keep {
		_ = os.RemoveAll(p.work)
	}
	p.unlock()
	p.unlock = nil
}

func (p *Plan) Apply(ready func() error) error {
	if p.unlock == nil || ready == nil {
		return ErrInvalid
	}
	defer p.Close()
	// The UI may have been suspended after the download completed.
	// Do not replace a different installation when it resumes.
	if err := validate(p, p.current); err != nil {
		return err
	}
	return p.apply(ready)
}

func checkVersion(dir, current string) error {
	path := filepath.Join(dir, "VERSION")
	if !plain(path, false) {
		return ErrLocation
	}
	b, err := os.ReadFile(path)
	if err != nil || versionFile(b, current) != nil {
		return ErrChanged
	}
	return nil
}

func (p *Plan) replaceFiles(ready func() error) (err error) {
	backup := filepath.Join(p.work, "previous")
	if err = os.Mkdir(backup, 0700); err != nil {
		return err
	}
	// The version marker and executable may never escape an existing install.
	if len(p.files) == 0 || !plain(p.dir, true) {
		return ErrLocation
	}
	for _, name := range p.files {
		src := filepath.Join(p.next, name)
		dst := filepath.Join(p.dir, name)
		parent := filepath.Dir(dst)
		if !plain(src, false) {
			return ErrInvalid
		}
		if !plain(parent, true) {
			if parent != filepath.Join(p.dir, "licenses") || os.Mkdir(parent, 0700) != nil {
				return ErrLocation
			}
		}
		if !plain(dst, false) {
			if _, e := os.Lstat(dst); !os.IsNotExist(e) {
				return ErrLocation
			}
		}
		if e := os.MkdirAll(filepath.Dir(filepath.Join(backup, name)), 0700); e != nil {
			return e
		}
	}
	type operation struct{ from, to string }
	var undo []operation
	move := func(from, to string) error {
		if e := os.Rename(from, to); e != nil {
			return e
		}
		undo = append(undo, operation{to, from})
		return nil
	}
	defer func() {
		if err == nil {
			return
		}
		for i := len(undo) - 1; i >= 0; i-- {
			op := undo[i]
			if e := os.Rename(op.from, op.to); e != nil {
				p.keep = true
				err = errors.Join(ErrRestore, e)
			}
		}
	}()
	for _, name := range p.files {
		dst := filepath.Join(p.dir, name)
		if plain(dst, false) {
			if err = move(dst, filepath.Join(backup, name)); err != nil {
				return err
			}
		}
		if err = move(filepath.Join(p.next, name), dst); err != nil {
			return err
		}
	}
	if err = checkVersion(p.dir, p.version); err != nil {
		return err
	}
	return ready()
}
