package update

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

// Only these files are managed inside an unpacked Windows or Linux install.
// In particular never replace an entire directory alongside a portable exe.
var windowsFiles = []string{
	"LICENSE", "NOTICE.md", "README.txt", "使用说明.txt", "VERSION", "licenses/Go-BSD.txt",
	"licenses/go-qrcode-MIT.txt", "licenses/x-sys-BSD.txt", "PhoneMic.exe",
}
var linuxCore = []string{
	"LICENSE", "NOTICE.md", "VERSION", "licenses/Go-BSD.txt", "licenses/go-qrcode-MIT.txt",
	"phone-mic-source", "phone-mic",
}
var linuxPanel = []string{"phone-mic.png", "panel.py"}
var linuxFrom = map[string]string{
	"phone-mic-source": "native/phone-mic-source", "phone-mic": "dist/phone-mic",
	"phone-mic.png": "desktop/phone-mic.png", "panel.py": "desktop/panel.py",
}

func paths(platform string, panel bool) map[string]string {
	files := windowsFiles
	prefix := "PhoneMic/"
	if platform == "linux" {
		prefix = "PhoneMic-Linux/"
		files = append([]string{}, linuxCore...)
		if panel {
			files = append(files, linuxPanel...)
		}
	}
	result := make(map[string]string, len(files))
	for _, dest := range files {
		source := dest
		if platform == "linux" && linuxFrom[dest] != "" {
			source = linuxFrom[dest]
		}
		result[prefix+source] = dest
	}
	return result
}

func cleanEntry(s string) bool {
	return s != "" && len(s) < 512 && utf8.ValidString(s) && !strings.ContainsAny(s, "\\:\x00") &&
		!strings.HasPrefix(s, "/") && s != "." && s != ".." && !strings.HasPrefix(s, "../") && path.Clean(s) == s && filepath.IsLocal(filepath.FromSlash(s))
}

const maxExtracted = 192 << 20

// Python's tarfile rounds the archive up to a 20-block record. archive/tar
// has already consumed the two end markers. Only zero-filled padding may
// follow them. Read through the end to verify the gzip checksum as well.
func tarPadding(r io.Reader) bool {
	const block = 512
	tail, err := io.ReadAll(io.LimitReader(r, 20*block))
	if err != nil || len(tail) >= 20*block || len(tail)%block != 0 {
		return false
	}
	for _, b := range tail {
		if b != 0 {
			return false
		}
	}
	return true
}

// All inputs have already passed signature and digest verification. These
// limits also reject malformed builds, link entries and ambiguous paths.
func unpack(f *os.File, dir, platform, version string, panel bool) error {
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	want := paths(platform, panel)
	seen := map[string]bool{}
	left := int64(maxExtracted)
	entry := func(name string, mode os.FileMode, size int64, r io.Reader) error {
		if mode.IsDir() {
			name = strings.TrimSuffix(name, "/")
		}
		k := strings.ToLower(name)
		if !cleanEntry(name) || seen[k] || len(seen) >= 192 || size < 0 || size > left || (!mode.IsRegular() && !mode.IsDir()) {
			return ErrInvalid
		}
		seen[k] = true
		left -= size
		dest := want[name]
		switch platform {
		case "darwin":
			if name == "Phone Mic.app" && mode.IsDir() {
				return nil
			}
			if !strings.HasPrefix(name, "Phone Mic.app/Contents/") && name != "Phone Mic.app/Contents" {
				return ErrInvalid
			}
			dest = strings.TrimPrefix(name, "Phone Mic.app/")
		case "windows":
			if !mode.IsDir() && dest == "" {
				return ErrInvalid
			}
		case "linux":
			if !strings.HasPrefix(name, "PhoneMic-Linux/") || mode.IsDir() {
				return ErrInvalid
			}
			if dest == "" {
				return nil
			}
		default:
			return ErrInvalid
		}
		if mode.IsDir() {
			return nil
		}
		if !cleanEntry(dest) || size == 0 {
			return ErrInvalid
		}
		dest = filepath.FromSlash(dest)
		if err := root.MkdirAll(filepath.Dir(dest), 0755); err != nil {
			return err
		}
		access := os.FileMode(0600)
		if platform == "darwin" {
			access = 0644
		}
		if dest == "phone-mic" || dest == "phone-mic-source" || dest == "panel.py" || dest == "PhoneMic.exe" {
			access = 0700
		}
		if filepath.ToSlash(dest) == "Contents/MacOS/PhoneMic" {
			access = 0755
		}
		out, err := root.OpenFile(dest, os.O_CREATE|os.O_EXCL|os.O_WRONLY, access)
		if err != nil {
			return err
		}
		n, err := io.Copy(out, io.LimitReader(r, size+1))
		if err == nil {
			err = out.Sync()
		}
		closeErr := out.Close()
		if err != nil || n != size {
			return ErrInvalid
		}
		return closeErr
	}
	if platform == "linux" {
		gz, err := gzip.NewReader(f)
		if err != nil {
			return ErrInvalid
		}
		defer gz.Close()
		t := tar.NewReader(io.LimitReader(gz, maxExtracted+1<<20))
		for {
			h, err := t.Next()
			if err == io.EOF {
				break
			}
			if err != nil || h.Typeflag != tar.TypeReg {
				return ErrInvalid
			}
			if err := entry(h.Name, h.FileInfo().Mode(), h.Size, t); err != nil {
				return err
			}
		}
		if !tarPadding(gz) {
			return ErrInvalid
		}
	} else {
		stat, err := f.Stat()
		if err != nil {
			return err
		}
		z, err := zip.NewReader(f, stat.Size())
		if err != nil || len(z.File) > 192 {
			return ErrInvalid
		}
		for _, v := range z.File {
			r, err := v.Open()
			if err != nil {
				return ErrInvalid
			}
			err = entry(v.Name, v.Mode(), int64(v.UncompressedSize64), r)
			r.Close()
			if err != nil {
				return err
			}
		}
	}
	if platform == "darwin" {
		for _, file := range []string{"Contents/Info.plist", "Contents/MacOS/PhoneMic", "Contents/_CodeSignature/CodeResources", "Contents/Resources/PhoneMic-Driver.pkg"} {
			if !seen[strings.ToLower("Phone Mic.app/"+file)] {
				return ErrInvalid
			}
		}
		return nil
	}
	for name := range want {
		if !seen[strings.ToLower(name)] {
			return ErrInvalid
		}
	}
	data, err := root.ReadFile("VERSION")
	if err != nil {
		return ErrInvalid
	}
	return versionFile(data, version)
}
