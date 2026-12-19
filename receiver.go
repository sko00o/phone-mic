package main

import (
	"crypto/rand"
	"crypto/subtle"
	"crypto/tls"
	"embed"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"math"
	"math/big"
	"net"
	"net/http"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

//go:embed web/*
var assets embed.FS

const frameBytes = 3840 // 40ms at 48kHz mono, signed little endian PCM
type sink interface {
	open(bool) int
	close()
	write([]byte)
	reset()
	played() uint64
	available() bool
	isDefault() bool
}
type endpoint struct{ IP, Interface string }

func addresses() []endpoint {
	items := []endpoint{}
	interfaces, _ := net.Interfaces()
	for _, dev := range interfaces {
		if (runtime.GOOS == "darwin" && !strings.HasPrefix(dev.Name, "en")) || dev.Flags&net.FlagUp == 0 || dev.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, _ := dev.Addrs()
		for _, a := range addrs {
			n, ok := a.(*net.IPNet)
			if ok && n.IP.To4() != nil && n.IP.IsPrivate() {
				items = append(items, endpoint{n.IP.String(), dev.Name})
			}
		}
	}
	return items
}
func network(ip net.IP) (*net.IPNet, error) {
	if ip.Equal(net.IPv4(127, 0, 0, 1)) {
		return &net.IPNet{IP: ip.To4(), Mask: net.CIDRMask(32, 32)}, nil
	}
	addrs, _ := net.InterfaceAddrs()
	for _, a := range addrs {
		n, ok := a.(*net.IPNet)
		if ok && ip.To4() != nil && ip.IsPrivate() && n.IP.Equal(ip) {
			return n, nil
		}
	}
	return nil, fmt.Errorf("Connect to Wi-Fi or Ethernet. 未检测到局域网地址，请连接 Wi-Fi 或网线。")
}
func randomKey() string {
	v := make([]byte, 24)
	if _, err := rand.Read(v); err != nil {
		panic(err)
	}
	return base64.RawURLEncoding.EncodeToString(v)
}
func equal(a, b string) bool { return a != "" && subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1 }

type stateView struct {
	URL, PIN, Leaf, Root, CertPath, Client, Error string
	Driver, Active, Default, Routing, Muted       bool
	Level                                         float64
	Frames, Played                                uint64
	AudioError                                    int
}
type server struct {
	sync.Mutex
	http                     *http.Server
	halt                     chan struct{}
	net                      *net.IPNet
	host                     string
	cert                     certInfo
	audio                    sink
	auto, closed             bool
	updatingUntil            time.Time
	secret, pin              string
	bad                      int
	nextAttempt              time.Time
	client, session, origin  string
	last, lastAudio, started time.Time
	muted                    bool
	routeCode                int
	level                    float64
	frames, expected         uint64
	pending                  map[uint64][]byte
	errorText                string
}

func launch(dir, addr string, auto bool, dev sink) (*server, error) {
	ip := net.ParseIP(addr)
	subnet, err := network(ip)
	if err != nil {
		return nil, err
	}
	info, err := certificate(dir, ip)
	if err != nil {
		return nil, err
	}
	l, err := net.Listen("tcp4", net.JoinHostPort(addr, "47831"))
	if err != nil {
		l, err = net.Listen("tcp4", net.JoinHostPort(addr, "0"))
		if err != nil {
			return nil, err
		}
	}
	s := &server{host: l.Addr().String(), net: subnet, cert: info, auto: auto, audio: dev, halt: make(chan struct{})}
	s.rotate()
	s.http = &http.Server{Handler: s, ReadHeaderTimeout: 4 * time.Second, ReadTimeout: 6 * time.Second, WriteTimeout: 6 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 8192,
		ErrorLog: log.New(io.Discard, "", 0), TLSConfig: &tls.Config{MinVersion: tls.VersionTLS12, Certificates: []tls.Certificate{info.pair}}}
	go func() {
		if err := s.http.ServeTLS(l, "", ""); err != nil && err != http.ErrServerClosed {
			s.Lock()
			s.errorText = err.Error()
			s.Unlock()
		}
	}()
	go func() {
		t := time.NewTicker(250 * time.Millisecond)
		defer t.Stop()
		for {
			select {
			case <-s.halt:
				return
			case <-t.C:
				s.Lock()
				s.expire()
				s.Unlock()
			}
		}
	}()
	return s, nil
}
func (s *server) expire() {
	if s.session != "" && time.Since(s.last) > 4*time.Second {
		s.end()
	}
}
func (s *server) end() {
	if s.session != "" && s.routeCode == 0 {
		s.audio.close()
	}
	s.session = ""
	s.client = ""
	s.origin = ""
	s.frames = 0
	s.level = 0
	s.muted = false
	s.routeCode = 0
	s.pending = nil
}

// An in-progress connection and the short installation handoff are mutually
// exclusive. If the updating client disappears, the reservation expires.
func (s *server) reserveUpdate() bool {
	s.Lock()
	defer s.Unlock()
	if s.session != "" || s.closed || time.Now().Before(s.updatingUntil) {
		return false
	}
	s.updatingUntil = time.Now().Add(45 * time.Second)
	return true
}
func (s *server) stop() {
	s.Lock()
	if s.closed {
		s.Unlock()
		return
	}
	s.closed = true
	s.end()
	close(s.halt)
	s.Unlock()
	s.http.Close()
}
func (s *server) rotate() {
	s.Lock()
	defer s.Unlock()
	s.end()
	s.secret = randomKey()
	n, err := rand.Int(rand.Reader, big.NewInt(100000000))
	if err != nil {
		panic(err)
	}
	s.pin = fmt.Sprintf("%08d", n)
	s.bad = 0
	s.nextAttempt = time.Time{}
}
func (s *server) status() stateView {
	s.Lock()
	defer s.Unlock()
	v := stateView{URL: "https://" + s.host + "/#" + s.secret, PIN: s.pin, Leaf: s.cert.leaf, Root: s.cert.root, CertPath: s.cert.path, Driver: s.audio.available(), Default: s.audio.isDefault(), Active: s.session != "", Client: s.client, Frames: s.frames, Muted: s.muted, AudioError: s.routeCode, Error: s.errorText}
	if v.Active && !v.Muted && time.Since(s.lastAudio) < 400*time.Millisecond {
		v.Level = s.level
	}
	if v.Active && s.routeCode == 0 {
		v.Played = s.audio.played()
		v.Routing = v.Driver && v.Played > 0
	}
	return v
}
func (s *server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	remote, _, _ := net.SplitHostPort(r.RemoteAddr)
	ip := net.ParseIP(remote)
	if r.Host != s.host || !s.net.Contains(ip) || (!ip.IsPrivate() && !ip.IsLoopback()) {
		http.Error(w, "Forbidden", 403)
		return
	}
	h := w.Header()
	h.Set("Cache-Control", "no-store")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Permissions-Policy", "microphone=(self), camera=(), geolocation=()")
	h.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; connect-src 'self'; worker-src 'self'; img-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
	if r.Method == http.MethodGet {
		file := map[string]string{"/": "index.html", "/app.js": "app.js", "/mic.js": "mic.js", "/style.css": "style.css"}[r.URL.Path]
		if r.URL.Path == "/output.js" {
			addr := r.URL.Query().Get("target")
			if !s.otherReceiver(addr) {
				http.Error(w, "Invalid LAN output", 400)
				return
			}
			h.Set("Content-Security-Policy", "default-src 'none'; connect-src https://"+addr+"/output/")
			file = "output.js"
		}
		if file == "" {
			http.NotFound(w, r)
			return
		}
		b, err := assets.ReadFile("web/" + file)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		kind := "text/javascript"
		if file == "index.html" {
			kind = "text/html"
		} else if file == "style.css" {
			kind = "text/css"
		}
		h.Set("Content-Type", kind+"; charset=utf-8")
		w.Write(b)
		return
	}
	path, allowed := s.outputRoute(w, r)
	if !allowed {
		http.Error(w, "Forbidden", 403)
		return
	}
	if r.Method == "OPTIONS" {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, frameBytes))
	if err != nil {
		http.Error(w, "Payload", 413)
		return
	}
	code, reply := s.accept(remote, path, r.Header, b)
	if reply != nil {
		h.Set("Content-Type", "application/json")
	}
	w.WriteHeader(code)
	if reply != nil {
		json.NewEncoder(w).Encode(reply)
	}
}
func (s *server) accept(ip, path string, h http.Header, b []byte) (int, any) {
	s.Lock()
	defer s.Unlock()
	if s.closed {
		return 503, nil
	}
	s.expire()
	key := h.Get("X-Phone-Key")
	now := time.Now()
	if path == "/pair" || path == "/start" {
		if !equal(s.secret, key) {
			if now.Before(s.nextAttempt) {
				return 429, nil
			}
			if path != "/pair" || !equal(s.pin, key) {
				s.bad++
				if s.bad >= 6 {
					s.nextAttempt = now.Add(time.Minute)
					s.bad = 0
				}
				return 401, nil
			}
		}
		if path == "/pair" {
			return 200, map[string]any{"key": s.secret, "driver": s.audio.available(), "busy": s.session != "", "platform": runtime.GOOS}
		}
		if s.session != "" || now.Before(s.updatingUntil) {
			return 409, nil
		}
		s.session = randomKey()
		s.client = ip
		s.origin = h.Get("Origin")
		s.last = now
		s.started = now
		s.lastAudio = time.Time{}
		s.pending = make(map[uint64][]byte)
		s.expected = 0
		s.routeCode = s.audio.open(s.auto)
		return 200, map[string]any{"session": s.session, "driver": s.routeCode == 0}
	}
	if !equal(s.session, key) || s.client != ip || s.origin != h.Get("Origin") {
		return 401, nil
	}
	switch path {
	case "/stop":
		s.end()
		return 204, nil
	case "/mute", "/resume":
		// Reject any speech packets still in flight from before the mute.
		if n := h.Get("X-Sequence"); n != "" {
			seq, err := strconv.ParseUint(n, 10, 53)
			if err != nil || seq < s.expected || seq > s.expected+1024 {
				return 400, nil
			}
			s.expected = seq
		}
		s.muted = path == "/mute"
		s.level = 0
		s.last = now
		s.pending = make(map[uint64][]byte)
		if s.routeCode == 0 {
			s.audio.reset()
		}
		return 204, nil
	case "/alive":
		s.last = now
		count := uint64(0)
		if s.routeCode == 0 {
			count = s.audio.played()
		}
		return 200, map[string]any{"played": count, "frames": s.frames, "driver": s.routeCode == 0 && s.audio.available(), "default": s.audio.isDefault()}
	case "/audio":
		seq, err := strconv.ParseUint(h.Get("X-Sequence"), 10, 53)
		if err != nil || len(b) != frameBytes || seq > s.expected+1024 {
			return 400, nil
		}
		if s.muted || seq < s.expected {
			return 204, nil
		}
		if seq > uint64(now.Sub(s.started)/(time.Millisecond*40))+10 {
			return 429, nil
		}
		s.last = now
		// Some HTTP/2 clients deliver concurrent requests out of order. Wait at
		// most two chunks, then skip the gap instead of replaying old speech.
		if seq >= s.expected+3 {
			s.expected = seq - 2
			for k := range s.pending {
				if k < s.expected {
					delete(s.pending, k)
				}
			}
			for s.expected < seq && s.pending[s.expected] == nil {
				s.expected++
			}
		}
		s.pending[seq] = b
		for {
			p := s.pending[s.expected]
			if p == nil {
				break
			}
			delete(s.pending, s.expected)
			s.expected++
			var sum float64
			for i := 0; i < len(p); i += 2 {
				f := float64(int16(binary.LittleEndian.Uint16(p[i:]))) / 32768
				sum += f * f
			}
			s.level = math.Sqrt(sum / (frameBytes / 2))
			s.lastAudio = now
			s.frames += frameBytes / 2
			if s.routeCode == 0 {
				s.audio.write(p)
			}
		}
		return 204, nil
	}
	return 404, nil
}
