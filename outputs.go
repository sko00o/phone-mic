package main

import (
	"net"
	"net/http"
	"strconv"
	"strings"
)

// Additional outputs are direct browser connections. A worker can contact just
// one explicit HTTPS origin in the receiver's own subnet. No server-side proxy.
func (s *server) otherReceiver(addr string) bool {
	host, port, err := net.SplitHostPort(addr)
	if err != nil || addr == s.host {
		return false
	}
	ip := net.ParseIP(host)
	p, err := strconv.ParseUint(port, 10, 16)
	return ip.To4() != nil && host == ip.String() && s.net.Contains(ip) &&
		(ip.IsPrivate() || ip.IsLoopback() && s.net.IP.IsLoopback()) &&
		err == nil && p >= 1024 && strconv.FormatUint(p, 10) == port
}

func (s *server) outputRoute(w http.ResponseWriter, r *http.Request) (string, bool) {
	origin := r.Header.Get("Origin")
	path, cross := strings.CutPrefix(r.URL.Path, "/output")
	if !cross {
		return r.URL.Path, r.Method == "POST" && origin == "https://"+s.host
	}
	addr, secure := strings.CutPrefix(origin, "https://")
	if !secure || !s.otherReceiver(addr) {
		return "", false
	}
	switch path {
	case "/pair", "/start", "/stop", "/alive", "/mute", "/resume", "/audio":
	default:
		return "", false
	}
	if r.Method == "OPTIONS" && r.Header.Get("Access-Control-Request-Method") == "POST" {
		h := w.Header()
		h.Set("Access-Control-Allow-Methods", "POST")
		h.Set("Access-Control-Allow-Headers", "X-Phone-Key, X-Sequence, Content-Type")
		h.Set("Access-Control-Max-Age", "300")
	} else if r.Method != "POST" || r.Header.Get("X-Phone-Key") == "" {
		return "", false
	}
	w.Header().Set("Vary", "Origin")
	w.Header().Set("Access-Control-Allow-Origin", origin)
	return path, true
}
