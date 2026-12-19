// Package update verifies stable Phone Mic releases before touching an installation.
package update

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	_ "embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	Repository = "sko00o/phone-mic"
	feedBase   = "https://github.com/" + Repository + "/releases/"
	Manifest   = "PhoneMic-Update.json"
	maxFeed    = 32 << 10
	maxArchive = 96 << 20
)

//go:embed release.pub
var publicText string

func publicKey() ed25519.PublicKey {
	b, _ := base64.StdEncoding.DecodeString(strings.TrimSpace(publicText))
	return ed25519.PublicKey(b)
}

var assetNames = map[string]string{
	"darwin":  "PhoneMic-macOS-universal.zip",
	"windows": "PhoneMic-Windows-x86_64.zip",
	"linux":   "PhoneMic-Linux-x86_64.tar.gz",
}
var stable = regexp.MustCompile("^(0|[1-9][0-9]{0,8})[.](0|[1-9][0-9]{0,8})[.](0|[1-9][0-9]{0,8})$")
var (
	ErrInvalid  = errors.New("invalid release signature, version or content")
	ErrNetwork  = errors.New("could not fetch the GitHub release")
	ErrLocation = errors.New("install Phone Mic in a writable, local application folder")
	ErrBusy     = errors.New("receiver in use or another update in progress")
	ErrStart    = errors.New("could not start the new receiver")
	ErrRestore  = errors.New("automatic recovery incomplete; keep the backup and reinstall")
	ErrChanged  = errors.New("the offered release has changed; check again")
)

func Newer(candidate, current string) bool {
	if !stable.MatchString(candidate) || !stable.MatchString(current) {
		return false
	}
	a, b := strings.Split(candidate, "."), strings.Split(current, ".")
	for i := range a {
		x, _ := strconv.Atoi(a[i])
		y, _ := strconv.Atoi(b[i])
		if x != y {
			return x > y
		}
	}
	return false
}

type Artifact struct {
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}
type Release struct {
	Schema    int                 `json:"schema"`
	Repo      string              `json:"repository"`
	Version   string              `json:"version"`
	Files     map[string]Artifact `json:"files"`
	alternate *githubRelease      // Transport hint only. Never encoded or used in verification.
}
type envelope struct {
	Data      json.RawMessage `json:"release"`
	Signature []byte          `json:"signature"`
}

func decode(data []byte, key ed25519.PublicKey) (Release, error) {
	var env envelope
	var r Release
	if len(data) > maxFeed || len(key) != ed25519.PublicKeySize || json.Unmarshal(data, &env) != nil || !ed25519.Verify(key, env.Data, env.Signature) {
		return r, ErrInvalid
	}
	dec := json.NewDecoder(bytes.NewReader(env.Data))
	dec.DisallowUnknownFields()
	if dec.Decode(&r) != nil || r.Schema != 1 || r.Repo != Repository || !stable.MatchString(r.Version) || len(r.Files) != len(assetNames) {
		return Release{}, ErrInvalid
	}
	for _, name := range assetNames {
		a := r.Files[name]
		hash, err := hex.DecodeString(a.SHA256)
		if err != nil || len(hash) != 32 || a.SHA256 != hex.EncodeToString(hash) || a.Size < 1 || a.Size > maxArchive {
			return Release{}, ErrInvalid
		}
	}
	return r, nil
}

// SignedManifest runs in the protected release job. The seed never ships with the app.
func SignedManifest(version string, dir string, seed []byte) ([]byte, error) {
	if !stable.MatchString(version) || len(seed) != ed25519.SeedSize {
		return nil, ErrInvalid
	}
	key := ed25519.NewKeyFromSeed(seed)
	if !bytes.Equal(key.Public().(ed25519.PublicKey), publicKey()) {
		return nil, ErrInvalid
	}
	r := Release{Schema: 1, Repo: Repository, Version: version, Files: map[string]Artifact{}}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	for _, name := range assetNames {
		f, err := root.Open(name)
		if err != nil {
			return nil, err
		}
		h := sha256.New()
		n, err := io.Copy(h, io.LimitReader(f, maxArchive+1))
		f.Close()
		if err != nil || n > maxArchive || n == 0 {
			return nil, ErrInvalid
		}
		r.Files[name] = Artifact{n, hex.EncodeToString(h.Sum(nil))}
	}
	data, err := json.Marshal(r)
	if err != nil {
		return nil, err
	}
	encoded, err := json.Marshal(envelope{data, ed25519.Sign(key, data)})
	if err != nil {
		return nil, err
	}
	if _, err = decode(encoded, publicKey()); err != nil {
		return nil, err
	}
	return append(encoded, '\n'), nil
}

func safeHost(u *url.URL) bool {
	return u.Scheme == "https" && u.User == nil && u.Port() == "" && slices.Contains([]string{
		"github.com", "api.github.com", "release-assets.githubusercontent.com", "objects.githubusercontent.com", "github-releases.githubusercontent.com",
	}, u.Host)
}

type client struct {
	key  ed25519.PublicKey
	http *http.Client
}

// Bound connection setup separately from larger transfers on slow links.
var releaseTransport = func() *http.Transport {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	dialer := &net.Dialer{Timeout: 9 * time.Second, KeepAlive: 30 * time.Second}
	tuneReleaseSockets(dialer)
	tr.DialContext = dialer.DialContext
	tr.ResponseHeaderTimeout = 14 * time.Second
	return tr
}()

func official() client {
	return client{publicKey(), &http.Client{Transport: releaseTransport, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if len(via) > 5 || !safeHost(r.URL) {
			return ErrInvalid
		}
		return nil
	}}}
}

func (c client) fetch(ctx context.Context, address string, limit int64, dst io.Writer) (int64, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil || !safeHost(req.URL) {
		return 0, ErrInvalid
	}
	req.Header.Set("User-Agent", "Phone-Mic-Updater")
	req.Header.Set("Accept-Encoding", "identity")
	req.Header.Set("Cache-Control", "no-cache")
	if strings.HasPrefix(address, apiBase+"assets/") {
		req.Header.Set("Accept", "application/octet-stream")
	} else if strings.HasPrefix(address, apiBase) {
		req.Header.Set("Accept", "application/vnd.github+json")
	}
	resp, err := c.http.Do(req)
	if errors.Is(err, ErrInvalid) {
		return 0, ErrInvalid
	}
	if err != nil {
		return 0, ErrNetwork
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 0, ErrNetwork
	}
	if resp.ContentLength > limit {
		return 0, ErrInvalid
	}
	n, err := io.Copy(dst, io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return 0, ErrNetwork
	}
	if n > limit {
		return 0, ErrInvalid
	}
	return n, nil
}

func (c client) latest(ctx context.Context) (Release, error) {
	primary, cancel := context.WithTimeout(ctx, 10*time.Second)
	var b bytes.Buffer
	_, err := c.fetch(primary, feedBase+"latest/download/"+Manifest, maxFeed, &b)
	cancel()
	if err == nil {
		return decode(b.Bytes(), c.key)
	}
	if !errors.Is(err, ErrNetwork) || ctx.Err() != nil {
		return Release{}, err
	}
	return c.latestViaAPI(ctx)
}

// Latest checks public release metadata without sending any pairing data.
func Latest(ctx context.Context, current string) (string, error) {
	if !stable.MatchString(current) {
		return "", ErrInvalid
	}
	r, err := official().latest(ctx)
	if err != nil {
		return "", err
	}
	if Newer(r.Version, current) {
		return r.Version, nil
	}
	return "", nil
}

func (c client) download(ctx context.Context, r Release, platform string, f *os.File) error {
	name := assetNames[platform]
	a := r.Files[name]
	if name == "" || !stable.MatchString(r.Version) || a.Size < 1 || a.Size > maxArchive {
		return ErrInvalid
	}
	ctx, cancel := context.WithTimeout(ctx, 8*time.Minute)
	defer cancel()
	direct := feedBase + "download/v" + r.Version + "/" + name
	download := func(address string) error {
		if err := f.Truncate(0); err != nil {
			return err
		}
		if _, err := f.Seek(0, io.SeekStart); err != nil {
			return err
		}
		h := sha256.New()
		n, err := c.fetch(ctx, address, a.Size, io.MultiWriter(f, h))
		if err != nil {
			return err
		}
		if n != a.Size || hex.EncodeToString(h.Sum(nil)) != a.SHA256 {
			return ErrInvalid
		}
		return f.Sync()
	}
	// Fall back only on a transport failure. A wrong signature, digest,
	// URL, length or version stops the update immediately.
	meta := r.alternate
	if meta == nil {
		if err := download(direct); !errors.Is(err, ErrNetwork) || ctx.Err() != nil {
			return err
		}
		index, err := c.metadata(ctx, r.Version)
		if err != nil {
			return err
		}
		meta = &index
	}
	file, err := meta.find(name, a.Size)
	if err != nil || file.Size != a.Size || meta.Tag != "v"+r.Version {
		return ErrInvalid
	}
	err = download(file.endpoint())
	if r.alternate != nil && errors.Is(err, ErrNetwork) && ctx.Err() == nil {
		return download(direct)
	}
	return err
}

func supported() bool {
	return runtime.GOOS == "darwin" && (runtime.GOARCH == "arm64" || runtime.GOARCH == "amd64") ||
		(runtime.GOOS == "windows" || runtime.GOOS == "linux") && runtime.GOARCH == "amd64"
}

func Code(err error) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, ErrNetwork):
		return "network"
	case errors.Is(err, ErrInvalid):
		return "invalid"
	case errors.Is(err, ErrBusy):
		return "busy"
	case errors.Is(err, ErrStart):
		return "launch"
	case errors.Is(err, ErrRestore):
		return "restore"
	case errors.Is(err, ErrChanged):
		return "changed"
	default:
		return "location"
	}
}

func versionFile(b []byte, version string) error {
	if !stable.MatchString(version) || strings.TrimSpace(string(b)) != version {
		return fmt.Errorf("%w: VERSION", ErrInvalid)
	}
	return nil
}
