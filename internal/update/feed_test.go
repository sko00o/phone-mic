package update

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestStableOrdering(t *testing.T) {
	for _, v := range []string{"1.10.0", "1.5.1", "2.0.0", "11.0.23"} {
		if !Newer(v, "1.5.0") {
			t.Error(v)
		}
	}
	for _, v := range []string{"", "v2.0.0", "1.5", "2.1.", "3.4.5.6", "3.4.5\n", "1.4.9999", "2.0.0-rc.1", "2.4.5+17", "1.5.0", "2.01.1", "9/../8.1.0", "-4.5.6", "999999999999999.0.0"} {
		if Newer(v, "1.5.0") {
			t.Error(v)
		}
	}
	if Newer("2.3.4", "broken") {
		t.Fatal("invalid installed version")
	}
}

func sample(data []byte) Release {
	r := Release{Schema: 1, Repo: Repository, Version: "2.1.0", Files: map[string]Artifact{}}
	for _, file := range assetNames {
		r.Files[file] = Artifact{int64(len(data)), fmt.Sprintf("%x", sha256.Sum256(data))}
	}
	return r
}
func signed(t *testing.T, priv ed25519.PrivateKey, r Release) []byte {
	t.Helper()
	b, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(envelope{Data: b, Signature: ed25519.Sign(priv, b)})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestManifest(t *testing.T) {
	key, priv, _ := ed25519.GenerateKey(rand.Reader)
	data := []byte("verified body")
	good := signed(t, priv, sample(data))
	if latest, err := decode(good, key); err != nil || latest.Version != "2.1.0" {
		t.Fatal(err)
	}
	if len(publicKey()) != ed25519.PublicKeySize {
		t.Fatal("release key not bundled")
	}
	if _, err := decode(good, publicKey()); err == nil {
		t.Fatal("accepted an untrusted key")
	}
	if _, err := SignedManifest("1.5.0", t.TempDir(), priv.Seed()); err == nil {
		t.Fatal("CI accepted a different key")
	}
	for _, bad := range [][]byte{nil, good[:125], append(good, 'x'), bytes.Replace(good, []byte("2.1.0"), []byte("2.2.0"), 1), bytes.Repeat([]byte(" "), maxFeed+1)} {
		if _, err := decode(bad, key); err == nil {
			t.Fatal("untrusted manifest")
		}
	}
	for _, modify := range []func(*Release){
		func(r *Release) { r.Repo = "another/repo" },
		func(r *Release) { r.Version = "2.2.0-rc" },
		func(r *Release) { r.Schema = 2 },
		func(r *Release) { delete(r.Files, assetNames["windows"]) },
		func(r *Release) { r.Files["extra.exe"] = Artifact{1, "zz"} },
		func(r *Release) { r.Files[assetNames["linux"]] = Artifact{maxArchive + 1, strings.Repeat("0", 64)} },
		func(r *Release) { r.Files[assetNames["darwin"]] = Artifact{8, strings.Repeat("b", 63)} },
	} {
		r := sample(data)
		modify(&r)
		if _, err := decode(signed(t, priv, r), key); err == nil {
			t.Fatal("accepted an unsupported package set")
		}
	}
}

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func reply(r *http.Request, status int, body []byte) *http.Response {
	return &http.Response{StatusCode: status, Body: io.NopCloser(bytes.NewReader(body)), Header: http.Header{}, ContentLength: int64(len(body)), Request: r}
}

func TestTransport(t *testing.T) {
	key, priv, _ := ed25519.GenerateKey(rand.Reader)
	b := []byte("verified test installer")
	r := sample(b)
	c := official()
	c.key = key
	calls := 0
	c.http.Transport = transport(func(req *http.Request) (*http.Response, error) {
		calls++
		if req.Method != "GET" || req.Header.Get("Authorization") != "" || req.Header.Get("Cookie") != "" || req.URL.RawQuery != "" {
			t.Fatal("leaked state to network")
		}
		if calls == 1 {
			if req.URL.String() != feedBase+"latest/download/"+Manifest {
				t.Fatal(req.URL)
			}
			response := reply(req, 302, nil)
			response.Header.Set("Location", "https://release-assets.githubusercontent.com/file")
			return response, nil
		}
		if calls == 2 {
			return reply(req, 200, signed(t, priv, r)), nil
		}
		if req.URL.String() != feedBase+"download/v2.1.0/"+assetNames[runtime.GOOS] {
			t.Fatal("wrong platform")
		}
		return reply(req, 200, b), nil
	})
	ctx := context.Background()
	got, err := c.latest(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for i, data := range [][]byte{b, []byte("invalid"), bytes.Repeat([]byte("x"), len(b)), append(b, '!')} {
		b = data
		f, err := os.CreateTemp(t.TempDir(), "asset")
		if err != nil {
			t.Fatal(err)
		}
		err = c.download(ctx, got, runtime.GOOS, f)
		f.Close()
		if (err == nil) != (i == 0) {
			t.Fatal(i, err)
		}
	}
	for _, raw := range []string{"http://github.com/file", "https://github.com.evil.example/x", "https://github.com:1234", "https://foo@github.com", "file:///tmp/file", "https://127.0.0.1"} {
		u, _ := url.Parse(raw)
		if safeHost(u) {
			t.Error(raw)
		}
		c.http.Transport = transport(func(req *http.Request) (*http.Response, error) {
			if req.URL.Host != "github.com" {
				t.Fatal("request reached wrong host")
			}
			resp := reply(req, 302, nil)
			resp.Header.Set("Location", raw)
			return resp, nil
		})
		if _, err := c.latest(ctx); err == nil {
			t.Fatal("unexpected redirect")
		}
	}
	for _, status := range []int{403, 404, 429, 500} {
		c.http.Transport = transport(func(r *http.Request) (*http.Response, error) { return reply(r, status, nil), nil })
		if _, err := c.latest(ctx); !errors.Is(err, ErrNetwork) {
			t.Fatal(err)
		}
	}
}

func TestMonitor(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	m := New("1.5.0")
	var checks, downloads atomic.Int32
	m.check = func(context.Context, string) (string, error) { checks.Add(1); return "", ErrNetwork }
	t.Setenv("PHONE_MIC_NO_UPDATE_CHECK", "1")
	m.Watch(ctx)
	if checks.Load() != 0 {
		t.Fatal("opt-out ignored")
	}
	m.Check(ctx, true)
	if m.State().Phase != "idle" {
		t.Fatal("background failure should stay quiet")
	}
	m.Check(ctx, false)
	if m.State().Error != "network" {
		t.Fatal(m.State())
	}
	m.check = func(context.Context, string) (string, error) { return "1.6.0", nil }
	m.Check(ctx, true)
	if m.State().Phase != "available" {
		t.Fatal(m.State())
	}
	m.Click(ctx, true)
	if m.State().Phase != "available" || m.State().Error != "busy" {
		t.Fatal("attempted to update during a stream")
	}
	wait := make(chan struct{})
	m.prepare = func(ctx context.Context, now, next string) (*Plan, error) {
		downloads.Add(1)
		<-wait
		return &Plan{version: next}, nil
	}
	for i := 0; i < 15; i++ {
		m.Click(ctx, false)
	}
	close(wait)
	m.pending.Wait()
	if m.State().Phase != "staged" || downloads.Load() != 1 {
		t.Fatal(m.State(), downloads.Load())
	}
	p := m.Take()
	if p == nil || m.Take() != nil || p.version != "1.6.0" {
		t.Fatal("duplicate install")
	}
	m.Finish(ErrBusy)
	if m.State().Phase != "available" {
		t.Fatal("lost deferred offer")
	}
	m.Finish(ErrStart)
	if m.State().Error != "launch" {
		t.Fatal(m.State())
	}
	m.Finish(nil)
	if m.State().Phase != "done" {
		t.Fatal(m.State())
	}
}
func TestCancelledDownload(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	m := New("1.5.0")
	m.check = func(context.Context, string) (string, error) { return "1.5.1", nil }
	m.prepare = func(ctx context.Context, _, _ string) (*Plan, error) { <-ctx.Done(); return nil, ctx.Err() }
	m.Check(ctx, false)
	m.Click(ctx, false)
	cancel()
	m.Discard()
	if m.Take() != nil || m.State().Phase != "error" {
		t.Fatal("cancel did not discard plan")
	}
}

func packaged(t *testing.T, platform string, extra string, link bool, version string) *os.File {
	t.Helper()
	f, err := os.CreateTemp(t.TempDir(), "test")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
	items := paths(platform, true)
	if extra != "" {
		items[extra] = "extra"
	}
	if platform == "linux" {
		gz := gzip.NewWriter(f)
		tw := tar.NewWriter(gz)
		for n, out := range items {
			b := []byte(out)
			if out == "VERSION" {
				b = []byte(version)
			}
			h := &tar.Header{Name: n, Mode: 0644, Size: int64(len(b)), Typeflag: tar.TypeReg}
			if link && n == extra {
				h.Typeflag = tar.TypeSymlink
				h.Linkname = "external"
				h.Size = 0
				b = nil
			}
			if err := tw.WriteHeader(h); err != nil {
				t.Fatal(err)
			}
			if _, err := tw.Write(b); err != nil {
				t.Fatal(err)
			}
		}
		if tw.Close() != nil || gz.Close() != nil {
			t.Fatal("archive close")
		}
	} else {
		zw := zip.NewWriter(f)
		for n, out := range items {
			h := &zip.FileHeader{Name: n, Method: zip.Deflate}
			if link && n == extra {
				h.SetMode(os.ModeSymlink | 0777)
			}
			w, err := zw.CreateHeader(h)
			if err != nil {
				t.Fatal(err)
			}
			if out == "VERSION" {
				out = version
			}
			if _, err = w.Write([]byte(out)); err != nil {
				t.Fatal(err)
			}
		}
		if zw.Close() != nil {
			t.Fatal("zip close")
		}
	}
	return f
}

func TestTarRecordPadding(t *testing.T) {
	for blocks := 0; blocks <= 20; blocks++ {
		padding := make([]byte, 512*blocks)
		if tarPadding(bytes.NewReader(padding)) != (blocks < 20) {
			t.Fatal("unexpected record padding decision", blocks)
		}
		if blocks > 0 {
			padding[len(padding)-1] = 1
			if tarPadding(bytes.NewReader(padding)) || tarPadding(bytes.NewReader(padding[:len(padding)-1])) {
				t.Fatal("accepted nonzero or partial padding")
			}
		}
	}
}

func TestExtraction(t *testing.T) {
	for _, platform := range []string{"windows", "linux"} {
		for _, tc := range []struct {
			extra   string
			link    bool
			version string
			ok      bool
		}{
			{"", false, "2.3.1", true}, {"", false, "2.3.0", false}, {"../escape", false, "2.3.1", false},
			{"PhoneMic-Linux/../../outside", false, "2.3.1", false}, {"C:/escape", false, "2.3.1", false},
			{"PhoneMic-Linux/bad", true, "2.3.1", false}, {"PhoneMic/link", true, "2.3.1", false},
			{"PhoneMic/evil\\file", false, "2.3.1", false}, {"PhoneMic-Linux/version", false, "2.3.1", false},
		} {
			d := t.TempDir()
			err := unpack(packaged(t, platform, tc.extra, tc.link, tc.version), d, platform, "2.3.1", false)
			if (err == nil) != tc.ok {
				t.Fatal(platform, tc, err)
			}
			if tc.ok && platform == "linux" && plain(filepath.Join(d, "panel.py"), false) {
				t.Fatal("headless install acquired a panel")
			}
		}
	}
}

func TestFileTransaction(t *testing.T) {
	for _, fail := range []bool{true, false} {
		dir := t.TempDir()
		w := filepath.Join(dir, "staged")
		next := filepath.Join(w, "next")
		files := []string{"VERSION", "licenses/example", "program"}
		for _, root := range []string{dir, next} {
			if err := os.MkdirAll(filepath.Join(root, "licenses"), 0700); err != nil {
				t.Fatal(err)
			}
			for _, n := range files {
				data := "1.0.0"
				if root == next {
					data = "1.0.1"
				}
				if err := os.WriteFile(filepath.Join(root, n), []byte(data), 0600); err != nil {
					t.Fatal(err)
				}
			}
		}
		untouched := filepath.Join(dir, "custom.ico")
		if err := os.WriteFile(untouched, []byte("original"), 0600); err != nil {
			t.Fatal(err)
		}
		p := Plan{dir: dir, work: w, next: next, version: "1.0.1", files: append(files, "optional"), unlock: func() {}}
		if err := os.WriteFile(filepath.Join(next, "optional"), []byte("new"), 0600); err != nil {
			t.Fatal(err)
		}
		err := p.replaceFiles(func() error {
			if checkVersion(dir, "1.0.1") != nil {
				t.Fatal("did not switch")
			}
			if fail {
				return ErrStart
			}
			return nil
		})
		p.Close()
		if fail != (err != nil) {
			t.Fatal(err)
		}
		expected := "1.0.1"
		if fail {
			expected = "1.0.0"
		}
		for _, n := range files {
			if got, e := os.ReadFile(filepath.Join(dir, n)); e != nil || string(got) != expected {
				t.Fatal(n, e)
			}
		}
		if plain(filepath.Join(dir, "optional"), false) == fail {
			t.Fatal("partial update")
		}
		if v, _ := os.ReadFile(untouched); string(v) != "original" {
			t.Fatal("custom file overwritten")
		}
		if _, e := os.Stat(w); !os.IsNotExist(e) {
			t.Fatal("backup left behind")
		}
	}
}

func TestUnsafePackageAndLock(t *testing.T) {
	d := t.TempDir()
	unlock, err := lock(d)
	if err != nil {
		t.Fatal(err)
	}
	if free, err := lock(d); err == nil {
		free()
		t.Fatal("duplicate lock")
	}
	unlock()
	w := filepath.Join(d, "up")
	next := filepath.Join(w, "next")
	if err = os.MkdirAll(next, 0700); err != nil {
		t.Fatal(err)
	}
	if err = os.Mkdir(filepath.Join(d, "program"), 0700); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(next, "program"), []byte("new"), 0600); err != nil {
		t.Fatal(err)
	}
	p := Plan{dir: d, work: w, next: next, files: []string{"program"}, version: "1.0.2"}
	if p.replaceFiles(func() error { return nil }) == nil || !plain(filepath.Join(d, "program"), true) {
		t.Fatal("clobbered a non-file")
	}
}

func TestReleasePackage(t *testing.T) {
	filename := os.Getenv("PHONE_MIC_TEST_ARCHIVE")
	if filename == "" {
		t.Skip("packaging job only")
	}
	v := os.Getenv("PHONE_MIC_TEST_VERSION")
	f, err := os.Open(filename)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	dest := filepath.Join(t.TempDir(), "next")
	if runtime.GOOS == "darwin" {
		dest += ".app"
	}
	if err = os.Mkdir(dest, 0755); err != nil {
		t.Fatal(err)
	}
	if err = unpack(f, dest, runtime.GOOS, v, true); err != nil {
		t.Fatal(err)
	}
	p := Plan{dir: dest, next: dest, version: v}
	if err = validate(&p, v); err != nil {
		t.Fatal(err)
	}
	// Run the complete download, verification and replacement transaction on
	// a throwaway older installation, using the actual distribution and an
	// in-memory, per-test signing key. Reject startup and verify rollback.
	const prior = "0.1.0"
	if runtime.GOOS == "darwin" {
		plist := filepath.Join(dest, "Contents", "Info.plist")
		for _, args := range [][]string{
			{"/usr/bin/plutil", "-replace", "CFBundleShortVersionString", "-string", prior, plist},
			{"/usr/bin/codesign", "--force", "-s", "-", "--timestamp=none", dest},
		} {
			if msg, e := exec.Command(args[0], args[1:]...).CombinedOutput(); e != nil {
				t.Fatal(e, string(msg))
			}
		}
	} else if err := os.WriteFile(filepath.Join(dest, "VERSION"), []byte(prior), 0600); err != nil {
		t.Fatal(err)
	}
	program := map[string]string{"darwin": "Contents/MacOS/PhoneMic", "windows": "PhoneMic.exe", "linux": "phone-mic"}[runtime.GOOS]
	if _, err := location(filepath.Join(dest, program), prior); runtime.GOOS != "linux" && err != nil {
		t.Fatal(err)
	}
	pkg, err := os.ReadFile(filename)
	if err != nil {
		t.Fatal(err)
	}
	key, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	r := sample(pkg)
	r.Version = v
	feed := signed(t, priv, r)
	c := official()
	c.key = key
	c.http.Transport = transport(func(req *http.Request) (*http.Response, error) {
		switch req.URL.String() {
		case feedBase + "latest/download/" + Manifest:
			return reply(req, 200, feed), nil
		case feedBase + "download/v" + v + "/" + assetNames[runtime.GOOS]:
			return reply(req, 200, pkg), nil
		default:
			return nil, ErrInvalid
		}
	})
	latest, err := c.latest(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	plan, err := c.prepare(t.Context(), dest, prior, latest)
	if err != nil {
		t.Fatal(err)
	}
	defer plan.Close()
	err = plan.Apply(func() error {
		view := Plan{dir: dest, next: dest, version: v}
		if err := validate(&view, v); err != nil {
			return err
		}
		return ErrStart
	})
	if !errors.Is(err, ErrStart) {
		t.Fatal("expected a rollback after switching to the new package", err)
	}
	if runtime.GOOS == "darwin" {
		if _, err = location(filepath.Join(dest, program), prior); err != nil {
			t.Fatal(err)
		}
	} else if err = checkVersion(dest, prior); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(plan.work); !os.IsNotExist(err) {
		t.Fatal("update work directory not removed")
	}
	t.Log("verified package, switched versions, restored previous installation on startup failure")

}

func TestFailedDownloadLeavesNoStaging(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	dir := t.TempDir()
	c := official()
	c.http.Transport = transport(func(r *http.Request) (*http.Response, error) { return nil, io.ErrUnexpectedEOF })
	_, err := c.prepare(ctx, dir, "1.5.0", sample([]byte("test")))
	if !errors.Is(err, ErrNetwork) {
		t.Fatal(err)
	}
	if names, e := os.ReadDir(dir); e != nil || len(names) != 0 {
		t.Fatal("staging left behind")
	}
}
