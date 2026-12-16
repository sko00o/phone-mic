package main

import (
	"bytes"
	"encoding/json"
	"net"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestOutputScope(t *testing.T) {
	_, subnet, _ := net.ParseCIDR("192.168.50.0/24")
	s := &server{host: "192.168.50.8:47831", net: subnet, audio: &fakeSink{}}
	s.rotate()
	good := "192.168.50.9:47831"
	if !s.otherReceiver(good) {
		t.Fatal("rejected LAN receiver")
	}
	for _, addr := range []string{"", "192.168.1.1:47831", "example.com:47831", "127.0.0.1:47831", "[::1]:47831", "192.168.50.9:22", "192.168.50.9:65536", "192.168.50.9:047831", s.host, good + "/", "user@" + good, good + "; *", good + "?q", good + "#x", "0.0.0.0:47831"} {
		if s.otherReceiver(addr) {
			t.Fatalf("accepted %q", addr)
		}
	}
	call := func(method, path, origin, remote, key string, status int) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, "https://"+s.host+path, nil)
		r.RemoteAddr = remote + ":30000"
		r.Header.Set("Origin", origin)
		r.Header.Set("X-Phone-Key", key)
		if method == "OPTIONS" {
			r.Header.Set("Access-Control-Request-Method", "POST")
		}
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s %s got %d want %d", method, path, w.Code, status)
		}
		return w
	}
	const phone = "192.168.50.21"
	origin := "https://" + good
	for _, bad := range []string{"https://example.org", "null", "http://" + good, origin + "/", "https://192.168.51.10:47831", "https://" + s.host} {
		w := call("OPTIONS", "/output/start", bad, phone, "", 403)
		if w.Header().Get("Access-Control-Allow-Origin") != "" {
			t.Error("CORS permitted")
		}
	}
	w := call("OPTIONS", "/output/start", origin, phone, "", 204)
	if w.Header().Get("Access-Control-Allow-Origin") != origin || w.Header().Get("Access-Control-Allow-Credentials") != "" {
		t.Fatal("incorrect CORS")
	}
	call("POST", "/pair", origin, phone, s.pin, 403)
	call("POST", "/output/pair", origin, "203.0.113.4", s.pin, 403)
	call("POST", "/output/pair", origin, phone, "", 403)
	call("POST", "/output/pair", origin, phone, "bad", 401)
	call("POST", "/output/start", origin, phone, s.pin, 401)
	call("POST", "/output/pair", origin, phone, s.pin, 200)
	call("POST", "/output/start", origin, phone, s.secret, 200)
	call("POST", "/output/alive", origin, phone, s.session, 200)
	call("POST", "/output/alive", "https://192.168.50.10:47831", phone, s.session, 401)
	call("POST", "/output/alive", origin, "192.168.50.22", s.session, 401)
	call("POST", "/alive", "https://"+s.host, phone, s.session, 401)
	call("POST", "/output/stop", origin, phone, s.session, 204)
	call("GET", "/output.js?target=203.0.113.1:47831", "", phone, "", 400)
	w = call("GET", "/output.js?target="+good, "", phone, "", 200)
	if w.Header().Get("Content-Security-Policy") != "default-src 'none'; connect-src "+origin+"/output/" {
		t.Fatal("unbounded worker")
	}
	for _, path := range []string{"/", "/app.js", "/mic.js", "/style.css"} {
		w = call("GET", path, "", phone, "", 200)
		if !strings.Contains(w.Header().Get("Content-Security-Policy"), "connect-src 'self';") || bytes.Contains(w.Body.Bytes(), []byte(s.secret)) {
			t.Fatalf("invalid public asset %s", path)
		}
	}
}
func TestBrowserOutputs(t *testing.T) {
	if os.Getenv("TEST_MULTI") != "1" {
		t.Skip("run with TEST_MULTI=1 and Playwright installed")
	}
	var receivers []*server
	for i := 0; i < 3; i++ {
		s, err := launch(t.TempDir(), "127.0.0.1", true, &fakeSink{})
		if err != nil {
			t.Fatal(err)
		}
		defer s.stop()
		receivers = append(receivers, s)
	}
	file := filepath.Join(t.TempDir(), "state.json")
	publish := func() {
		states := make([]stateView, 0, 3)
		for _, s := range receivers {
			states = append(states, s.status())
		}
		v, err := json.Marshal(states)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file+".tmp", v, 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(file+".tmp", file); err != nil {
			t.Fatal(err)
		}
	}
	publish()
	cmd := exec.Command("node", "tests/multi.cjs", file)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer cmd.Process.Kill()
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	tick := time.NewTicker(50 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case err := <-done:
			if err != nil {
				t.Fatal(err)
			}
			return
		case <-tick.C:
			if os.Remove(file+".rotate") == nil {
				receivers[2].rotate()
			}
			publish()
		}
	}
}
