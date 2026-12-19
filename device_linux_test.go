package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"math"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestPairingPage(t *testing.T) {
	v := consoleView{PIN: "12345678", Name: "test<host>", Address: "https://192.0.2.8:47831/", QR: "dGVzdA=="}
	for zh, label := range map[bool]string{false: "Start streaming", true: "开始传音"} {
		var page bytes.Buffer
		if err := pairingPage(&page, v, zh); err != nil {
			t.Fatal(err)
		}
		for _, text := range []string{label, "1234 5678", "test&lt;host&gt;", v.Address, v.QR, "PhoneMic-Root.cer"} {
			if !strings.Contains(page.String(), text) {
				t.Errorf("pairing page missing %q", text)
			}
		}
		if strings.Contains(page.String(), "#ZgotmplZ") || strings.Contains(page.String(), v.Name) {
			t.Error("invalid HTML template escaping")
		}
	}
}

func TestIsolatedPipeWire(t *testing.T) {
	dir := os.Getenv("PHONE_MIC_ISOLATED")
	if dir == "" || dir != os.Getenv("XDG_RUNTIME_DIR") || !strings.HasPrefix(dir, "/tmp/phone-mic-test.") {
		t.Skip("run through scripts/linux-test.sh")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 35*time.Second)
	defer cancel()
	dev, err := startSource(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer dev.conn.Close()
	s, err := launch(t.TempDir(), "127.0.0.1", false, dev)
	if err != nil {
		t.Fatal(err)
	}
	defer s.stop()
	if err := privateDir(filepath.Dir(socketPath())); err != nil {
		t.Fatal(err)
	}
	l, err := net.Listen("unix", socketPath())
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	if err = os.Chmod(socketPath(), 0600); err != nil {
		t.Fatal(err)
	}
	go console(l, s, dev)
	await := func(predicate func() bool) {
		t.Helper()
		for i := 0; i < 120; i++ {
			if predicate() {
				return
			}
			time.Sleep(40 * time.Millisecond)
		}
		t.Fatal("PipeWire did not become ready")
	}
	await(dev.isDefault)
	state, err := request("status")
	if err != nil || state.PIN != "" || state.Link != "" || state.QR != "" || !state.Driver || state.Version != buildVersion {
		t.Fatal("private control socket failure", err)
	}
	for _, args := range [][]string{{"-a", "python3", "tests/panel_test.py"}, {"-a", "python3", "tests/panel_test.py", "en"}, {"-a", "tests/launcher.sh"}} {
		cmd := exec.CommandContext(ctx, "xvfb-run", args...)
		if log, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("GTK panel %v: %s", err, log)
		} else {
			t.Log(string(log))
		}
	}
	var captured bytes.Buffer
	rec := exec.CommandContext(ctx, "ffmpeg", "-nostdin", "-loglevel", "error", "-f", "pulse", "-sample_rate", "48000", "-channels", "1", "-fragment_size", "3840", "-i", "phone_mic", "-t", "3.2", "-ac", "1", "-ar", "48000", "-f", "s16le", "pipe:1")
	rec.Stdout = &captured
	rec.Stderr = os.Stderr
	if err := rec.Start(); err != nil {
		t.Fatal(err)
	}
	defer rec.Process.Kill()
	await(func() bool { v := dev.state.Load(); return v != nil && v.Reading == 1 })
	h := http.Header{"Origin": {"https://" + s.host}, "X-Phone-Key": {s.secret}}
	code, data := s.accept("127.0.0.1", "/start", h, nil)
	if code != 200 {
		t.Fatal(code)
	}
	h.Set("X-Phone-Key", data.(map[string]any)["session"].(string))
	tone := make([]byte, frameBytes)
	for i := 0; i < len(tone)/2; i++ {
		sample := int16(8192 * math.Sin(float64(i)*2*math.Pi*500/48000))
		binary.LittleEndian.PutUint16(tone[2*i:], uint16(sample))
	}
	start := time.Now()
	for n := 0; n < 35; n++ {
		h.Set("X-Sequence", strconv.Itoa(n))
		if code, _ := s.accept("127.0.0.1", "/audio", h, tone); code != 204 {
			t.Fatal(code)
		}
		time.Sleep(time.Until(start.Add(time.Duration(n+1) * 40 * time.Millisecond)))
	}
	h.Set("X-Sequence", "35")
	if code, _ := s.accept("127.0.0.1", "/mute", h, nil); code != 204 {
		t.Fatal(code)
	}
	if result, e := request("reserve-update"); e != nil || result.Reserved || !result.Active || !result.Muted {
		t.Fatal("allowed update while phone was muted", e)
	}
	if err := rec.Wait(); err != nil {
		t.Fatal(err)
	}
	buf := captured.Bytes()
	crossings, tail := 0, 0
	var last int16
	for i := 0; i < len(buf)-1; i += 2 {
		cur := int16(binary.LittleEndian.Uint16(buf[i:]))
		if last <= 0 && cur > 0 {
			crossings++
		}
		if i >= len(buf)-24000 && math.Abs(float64(cur)) > 4 {
			tail++
		}
		last = cur
	}
	if crossings < 440 || crossings > 810 || tail > 0 {
		t.Fatalf("PCM crossings=%d tail=%d", crossings, tail)
	}
	t.Logf("500 Hz PCM reached PulseAudio (%d crossings), mute cleared the final 250 ms", crossings)
}
