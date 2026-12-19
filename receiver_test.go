package main

import (
	"bytes"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

type fakeSink struct {
	data              []byte
	running, selected bool
}

func (f *fakeSink) open(auto bool) int { f.running = true; f.selected = auto; f.data = nil; return 0 }
func (f *fakeSink) close()             { f.running = false; f.selected = false }
func (f *fakeSink) write(b []byte)     { f.data = append(f.data, b...) }
func (f *fakeSink) reset()             { f.data = nil }
func (f *fakeSink) played() uint64     { return uint64(len(f.data) / 2) }
func (f *fakeSink) available() bool    { return true }
func (f *fakeSink) isDefault() bool    { return f.selected }

func TestLANAndTLS(t *testing.T) {
	if _, err := network(net.ParseIP("0.0.0.0")); err == nil {
		t.Fatal("wildcard")
	}
	if _, err := network(net.ParseIP("203.0.113.5")); err == nil {
		t.Fatal("public")
	}
	dir := t.TempDir()
	pair, err := certificate(dir, net.ParseIP("192.0.2.16"))
	if err != nil {
		t.Fatal(err)
	}
	pair2, err := certificate(dir, net.ParseIP("192.0.2.16"))
	if err != nil || pair2.leaf != pair.leaf {
		t.Fatal("certificate did not persist")
	}
	data, err := os.ReadFile(pair.path)
	if err != nil {
		t.Fatal(err)
	}
	root, err := x509.ParseCertificate(data)
	if err != nil {
		t.Fatal(err)
	}
	if !root.IsCA || !root.MaxPathLenZero || !root.PermittedDNSDomainsCritical || root.PermittedIPRanges[0].String() != "192.0.2.16/32" {
		t.Fatal("unexpected authority")
	}
	roots := x509.NewCertPool()
	roots.AddCert(root)
	leaf, err := x509.ParseCertificate(pair.pair.Certificate[0])
	if err != nil {
		t.Fatal(err)
	}
	if _, err = leaf.Verify(x509.VerifyOptions{Roots: roots, DNSName: "192.0.2.16"}); err != nil {
		t.Fatal(err)
	}
	if len(leaf.AuthorityKeyId) == 0 || !bytes.Equal(leaf.AuthorityKeyId, root.SubjectKeyId) {
		t.Fatal("missing key identifier")
	}
	if leaf.VerifyHostname("192.0.2.17") == nil {
		t.Fatal("accepted wrong ip")
	}
	file, _ := os.Stat(filepath.Join(filepath.Dir(pair.path), "..", "identity.pem"))
	if runtime.GOOS != "windows" && file.Mode().Perm() != 0600 {
		t.Fatal("identity permissions")
	}
}

// receiverClient posts to a loopback receiver using its own test certificate.
func receiverClient(t *testing.T, s *server) func(path, key, org, seq string, data []byte, status int) map[string]any {
	t.Helper()
	root, _ := x509.ParseCertificate(s.cert.pair.Certificate[1])
	roots := x509.NewCertPool()
	roots.AddCert(root)
	c := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots}, ForceAttemptHTTP2: true}, Timeout: 3 * time.Second}
	origin := "https://" + s.host
	t.Cleanup(c.CloseIdleConnections)
	return func(path, key, org, seq string, data []byte, status int) map[string]any {
		t.Helper()
		req, _ := http.NewRequest("POST", origin+path, bytes.NewReader(data))
		req.Header.Set("X-Phone-Key", key)
		req.Header.Set("Origin", org)
		req.Header.Set("X-Sequence", seq)
		resp, err := c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		if resp.ProtoMajor != 2 || resp.StatusCode != status {
			t.Fatalf("%s %s expected %d got %d", resp.Proto, path, status, resp.StatusCode)
		}
		var obj map[string]any
		if status == 200 && json.Unmarshal(b, &obj) != nil {
			t.Fatal("response")
		}
		return obj
	}
}

func TestServer(t *testing.T) {
	fake := &fakeSink{}
	s, err := launch(t.TempDir(), "127.0.0.1", true, fake)
	if err != nil {
		t.Fatal(err)
	}
	defer s.stop()
	origin := "https://" + s.host
	run := receiverClient(t, s)
	v := s.status()
	run("/pair", v.PIN, "https://bad.example", "", nil, 403)
	run("/pair", "unknown", origin, "", nil, 401)
	run("/start", v.PIN, origin, "", nil, 401)
	tok := run("/pair", v.PIN, origin, "", nil, 200)["key"].(string)
	id := run("/start", tok, origin, "", nil, 200)["session"].(string)
	run("/start", tok, origin, "", nil, 409)
	run("/audio", tok, origin, "0", make([]byte, frameBytes), 401)
	run("/audio", id, origin, "0", make([]byte, frameBytes+1), 413)
	run("/audio", id, origin, "0", make([]byte, 123), 400)
	a := bytes.Repeat([]byte{24}, frameBytes)
	b := bytes.Repeat([]byte{38}, frameBytes)
	run("/audio", id, origin, "1", b, 204)
	run("/audio", id, origin, "0", a, 204)
	run("/audio", id, origin, "0", a, 204)
	if !bytes.Equal(fake.data, append(a, b...)) || !s.status().Routing || s.status().Frames != 3840 || s.status().Level <= 0 {
		t.Fatal("data mismatch")
	}
	run("/mute", id, origin, "3", nil, 204)
	run("/audio", id, origin, "2", b, 204)
	if len(fake.data) != 0 || !s.status().Muted {
		t.Fatal("mute")
	}
	run("/resume", id, origin, "3", nil, 204)
	run("/audio", id, origin, "2", b, 204)
	run("/audio", id, origin, "3", a, 204)
	if !bytes.Equal(fake.data, a) {
		t.Fatal("resume")
	}
	run("/stop", id, origin, "", nil, 204)
	if fake.running || fake.selected {
		t.Fatal("device left open")
	}
	id = run("/start", tok, origin, "", nil, 200)["session"].(string)
	s.Lock()
	s.last = time.Now().Add(-5 * time.Second)
	s.Unlock()
	run("/alive", id, origin, "", nil, 401)
	if s.status().Active {
		t.Fatal("expiry")
	}
	run("/start", tok, origin, "", nil, 200)
	s.rotate()
	run("/start", tok, origin, "", nil, 401)
	for i := 0; i < 5; i++ {
		run("/pair", "bad", origin, "", nil, 401)
	}
	run("/pair", "bad", origin, "", nil, 429)
	if s.status().Active || s.status().PIN == v.PIN {
		t.Fatal("revoke")
	}
}
func TestBrowserEndpoint(t *testing.T) {
	path := os.Getenv("TEST_PHONE_FILE")
	if path == "" {
		t.Skip("manual browser integration")
	}
	f := &fakeSink{}
	s, err := launch(t.TempDir(), "127.0.0.1", true, f)
	if err != nil {
		t.Fatal(err)
	}
	defer s.stop()
	defer os.Remove(path)
	for i := 0; i < 2400; i++ {
		if _, err := os.Stat(path + ".done"); err == nil {
			os.Remove(path + ".done")
			return
		}
		data, _ := json.Marshal(s.status())
		os.WriteFile(path+".tmp", data, 0600)
		os.Rename(path+".tmp", path)
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("browser test timed out")
}

func TestUpdateReservation(t *testing.T) {
	s, err := launch(t.TempDir(), "127.0.0.1", false, &fakeSink{})
	if err != nil {
		t.Fatal(err)
	}
	defer s.stop()
	h := http.Header{"X-Phone-Key": {s.secret}}
	send := func(path string, want int) any {
		t.Helper()
		code, data := s.accept("127.0.0.1", path, h, nil)
		if code != want {
			t.Fatalf("%s: got %d, want %d", path, code, want)
		}
		return data
	}
	h.Set("X-Phone-Key", send("/start", 200).(map[string]any)["session"].(string))
	if s.reserveUpdate() {
		t.Fatal("interrupted a stream")
	}
	send("/mute", 204)
	if s.reserveUpdate() {
		t.Fatal("interrupted a muted session")
	}
	send("/stop", 204)
	if !s.reserveUpdate() || s.reserveUpdate() {
		t.Fatal("reservation not exclusive")
	}
	h.Set("X-Phone-Key", s.secret)
	send("/start", 409)
	s.Lock()
	s.updatingUntil = time.Now().Add(-time.Second)
	s.Unlock()
	send("/start", 200)
}
