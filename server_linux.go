package main

import (
	"bufio"
	"context"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io"
	"log"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	qrcode "github.com/skip2/go-qrcode"
	"local/phonemic/internal/update"
)

var chinese = func() bool {
	for _, key := range []string{"LANGUAGE", "LC_ALL", "LC_MESSAGES", "LANG"} {
		if lang := os.Getenv(key); lang != "" {
			return strings.HasPrefix(strings.ToLower(lang), "zh")
		}
	}
	return false
}()

//go:embed linux/desktop/remote.html
var pageHTML string

type consoleView struct {
	Version                                                       string
	Updates                                                       update.State
	Reserved                                                      bool
	Address, Name, PIN, Link, Leaf, Root, CertPath, Client, Error string
	Active, Muted, Driver, Default, Reading                       bool
	Frames, Played, Accepted, Dropped                             uint64
	Node                                                          uint32
	Level                                                         float64
	QR                                                            string
}

func dataDir() string {
	dir := os.Getenv("XDG_STATE_HOME")
	if dir == "" {
		home, _ := os.UserHomeDir()
		dir = filepath.Join(home, ".local/state")
	}
	return filepath.Join(dir, "phone-mic")
}
func socketPath() string {
	base := os.Getenv("XDG_RUNTIME_DIR")
	if base == "" {
		base = fmt.Sprintf("/run/user/%d", os.Getuid())
	}
	return filepath.Join(base, "phone-mic", "control.sock")
}
func privateDir(dir string) error {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	fi, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	if !fi.IsDir() || fi.Mode().Perm()&0077 != 0 || fi.Sys().(*syscall.Stat_t).Uid != uint32(os.Getuid()) {
		return errors.New("unsafe permissions for " + dir)
	}
	return nil
}
func console(l net.Listener, s *server, d *linuxSource) {
	host, _ := os.Hostname()
	for {
		conn, e := l.Accept()
		if e != nil {
			return
		}
		go func(c net.Conn) {
			defer c.Close()
			c.SetDeadline(time.Now().Add(3 * time.Second))
			command, err := bufio.NewReaderSize(c, 80).ReadString('\n')
			if err != nil {
				return
			}
			reserved := false
			switch command {
			case "reserve-update\n":
				reserved = s.reserveUpdate()
			case "rotate\n":
				s.rotate()
			case "status\n", "pair\n":
			default:
				return
			}
			v := s.status()
			x := consoleView{Version: buildVersion, Updates: linuxUpdates.State(), Reserved: reserved, Address: strings.SplitN(v.URL, "#", 2)[0], Name: host, Leaf: v.Leaf, Root: v.Root, CertPath: v.CertPath, Client: v.Client,
				Active: v.Active, Muted: v.Muted, Driver: v.Driver, Default: v.Default, Frames: v.Frames, Played: v.Played, Level: v.Level, Error: v.Error}
			if state := d.state.Load(); state != nil {
				x.Node = state.Node
				x.Reading = state.Reading == 1
				if state.Epoch == d.epoch.Load() {
					x.Accepted = state.Accepted
					x.Dropped = state.Lost
				}
			}
			if command == "pair\n" || command == "rotate\n" {
				x.PIN = v.PIN
				x.Link = v.URL
				png, err := qrcode.Encode(v.URL, qrcode.Medium, 328)
				if err != nil {
					return
				}
				x.QR = base64.StdEncoding.EncodeToString(png)
			}
			json.NewEncoder(c).Encode(x)
		}(conn)
	}
}
func serve(ip string) error {
	if os.Getuid() == 0 {
		return errors.New("run in the desktop user's PipeWire session")
	}
	if parsed := net.ParseIP(ip); parsed == nil || parsed.To4() == nil || !parsed.IsPrivate() {
		return errors.New("expected a private IPv4 address")
	}
	if _, e := network(net.ParseIP(ip)); e != nil {
		return e
	}
	path := socketPath()
	for _, dir := range []string{filepath.Dir(path), dataDir()} {
		if err := privateDir(dir); err != nil {
			return err
		}
	}
	guard, err := os.OpenFile(filepath.Join(filepath.Dir(path), "receiver.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	defer guard.Close()
	if err = syscall.Flock(int(guard.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return fmt.Errorf("receiver already running: %w", err)
	}
	if fi, e := os.Lstat(path); e == nil {
		if fi.Mode()&os.ModeSocket == 0 {
			return errors.New("unexpected file in place of private control socket")
		}
		if err = os.Remove(path); err != nil {
			return err
		}
	}
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()
	dev, err := startSource(ctx)
	if err != nil {
		return err
	}
	defer dev.conn.Close()
	s, err := launch(dataDir(), ip, false, dev)
	if err != nil {
		return err
	}
	defer s.stop()
	if s.host != net.JoinHostPort(ip, "47831") {
		return errors.New("preferred address already in use")
	}
	listener, err := net.Listen("unix", path)
	if err != nil {
		return err
	}
	defer listener.Close()
	if err = os.Chmod(path, 0600); err != nil {
		return err
	}
	go linuxUpdates.Watch(ctx)
	go console(listener, s, dev)
	log.Printf("Phone Mic ready on %s (local subnet %s), PipeWire source phone_mic", s.host, s.net)
	check := time.NewTicker(20 * time.Second)
	defer check.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case err := <-dev.failed:
			return err
		case <-check.C:
			if current, e := network(net.ParseIP(ip)); e != nil || current.String() != s.net.String() {
				return errors.New("private network changed")
			}
			if s.status().Error != "" {
				return errors.New("HTTPS listener closed")
			}
		}
	}
}
func request(cmd string) (v consoleView, err error) {
	conn, err := net.DialTimeout("unix", socketPath(), 2*time.Second)
	if err != nil {
		return v, err
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(4 * time.Second))
	if _, err = fmt.Fprintln(conn, cmd); err == nil {
		err = json.NewDecoder(conn).Decode(&v)
	}
	return
}
func run(args []string) error {
	command := "status"
	if len(args) > 0 {
		command = args[0]
	}
	action := "status"
	switch command {
	case "version", "--version":
		fmt.Println(buildVersion)
		return nil
	case "check-update", "update", "update-json":
		return linuxUpdateCommand(args)
	case "serve":
		if len(args) != 2 {
			return errors.New("usage: phone-mic serve PRIVATE_IPV4")
		}
		return serve(args[1])
	case "pair", "page", "pair-json", "qr":
		action = "pair"
	case "rotate":
		action = "rotate"
	case "status", "json", "certificate":
	default:
		return errors.New("usage: phone-mic [status|pair|rotate|json|pair-json|qr|page|certificate|version|check-update|update]")
	}
	v, err := request(action)
	if err != nil {
		return fmt.Errorf(ui("Phone Mic 未运行，检查 systemctl --user status phone-mic.service (%w)", "Phone Mic unavailable. Check systemctl --user status phone-mic.service (%w)"), err)
	}
	switch command {
	case "json", "pair-json":
		return json.NewEncoder(os.Stdout).Encode(v)
	case "qr":
		b, e := base64.StdEncoding.DecodeString(v.QR)
		if e != nil {
			return e
		}
		_, e = os.Stdout.Write(b)
		return e
	case "certificate":
		b, e := os.ReadFile(v.CertPath)
		if e != nil {
			return e
		}
		if fingerprint(b) != v.Root {
			return errors.New("certificate changed")
		}
		_, e = os.Stdout.Write(b)
		return e
	case "page":
		return pairingPage(os.Stdout, v, chinese)
	}
	source := ui("输入空闲", "Input idle")
	if v.Reading {
		source = ui("应用正在收音", "Input in use")
	}
	if !v.Driver {
		source = ui("未连接 PipeWire", "PipeWire offline")
	}
	conn := ui("等待手机连接", "Waiting for phone")
	if v.Active {
		conn = ui("正在传音", "Streaming")
	}
	if v.Muted {
		conn = ui("手机已静音", "Phone muted")
	}
	fmt.Printf(ui("Phone Mic · %s    %s\n%s · %s · 默认输入=%t\n", "Phone Mic · %s    %s\n%s · %s · Default input=%t\n"), v.Name, v.Address, conn, source, v.Default)
	if action == "status" {
		if v.Updates.Phase == "available" {
			fmt.Printf(ui("可更新到 %s，运行 phone-mic update。\n", "Update %s available. Run phone-mic update.\n"), v.Updates.Latest)
		}

		fmt.Printf(ui("接收 %d 帧 · 应用读取 %d 帧 · 驱动丢弃 %d 帧\n用 phone-mic pair 查看私密配对码和二维码。\n", "Frames received %d · read %d · discarded %d\nRun phone-mic pair for the private PIN and QR code.\n"), v.Frames, v.Played, v.Dropped)
		return nil
	}
	q, err := qrcode.New(v.Link, qrcode.Medium)
	if err != nil {
		return err
	}
	fmt.Println(q.ToSmallString(false))
	fmt.Printf(ui("配对码  %s  ·  仅限本人使用\n网站证书 SHA-256  %s\n本地根证书 SHA-256  %s\n", "PIN  %s  ·  Keep private\nWebsite SHA-256  %s\nLocal root SHA-256  %s\n"), v.PIN, v.Leaf, v.Root)
	return nil
}

func pairingPage(w io.Writer, v consoleView, chinese bool) error {
	t, e := template.New("pairing").Parse(pageHTML)
	if e != nil {
		return e
	}
	return t.Execute(w, struct {
		consoleView
		Chinese bool
	}{v, chinese})
}

func main() {
	syscall.Umask(0077)
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
