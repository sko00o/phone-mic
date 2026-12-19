package update

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"runtime"
	"testing"
)

func TestAPIFallback(t *testing.T) {
	data := []byte("trusted package")
	name := assetNames[runtime.GOOS]
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	rel := sample(data)
	msg := signed(t, priv, rel)
	meta := githubRelease{Tag: "v" + rel.Version, Assets: []githubAsset{
		{ID: 42, Name: Manifest, State: "uploaded", Size: int64(len(msg))},
		{ID: 17, Name: name, State: "uploaded", Size: int64(len(data))},
	}}
	for _, failAt := range []string{"latest", "package"} {
		t.Run(failAt, func(t *testing.T) {
			c := official()
			c.key = pub
			calls := 0
			c.http.Transport = transport(func(r *http.Request) (*http.Response, error) {
				calls++
				if r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" || r.URL.RawQuery != "" {
					t.Fatal("unexpected credentials")
				}
				switch r.URL.String() {
				case feedBase + "latest/download/" + Manifest:
					if failAt == "latest" {
						return nil, context.DeadlineExceeded
					}
					return reply(r, 200, msg), nil
				case feedBase + "download/v" + rel.Version + "/" + name:
					if failAt != "package" {
						t.Fatal("direct route should not be required")
					}
					// A failed first request may already have written bytes.
					resp := reply(r, 200, nil)
					resp.Body = io.NopCloser(io.MultiReader(bytes.NewBufferString("old"), brokenRead{}))
					return resp, nil
				case apiBase + "latest", apiBase + "tags/v" + rel.Version:
					if r.Header.Get("Accept") != "application/vnd.github+json" {
						t.Fatal("missing metadata accept header")
					}
					b, _ := json.Marshal(meta)
					return reply(r, 200, b), nil
				case apiBase + "assets/42", apiBase + "assets/17":
					if r.Header.Get("Accept") != "application/octet-stream" {
						t.Fatal("missing binary accept header")
					}
					if r.URL.String() == apiBase+"assets/42" {
						return reply(r, 200, msg), nil
					}
					return reply(r, 200, data), nil
				default:
					t.Fatal("unexpected request", r.URL.Host)
					return nil, ErrInvalid
				}
			})
			r, err := c.latest(t.Context())
			if err != nil || r.Version != rel.Version {
				t.Fatal("manifest", err)
			}
			f, err := os.CreateTemp(t.TempDir(), "update")
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			if err := c.download(t.Context(), r, runtime.GOOS, f); err != nil {
				t.Fatal(err)
			}
			b, e := os.ReadFile(f.Name())
			if e != nil || !bytes.Equal(b, data) || calls != 4 {
				t.Fatal("bad package or redundant requests", calls)
			}
		})
	}
}

type brokenRead struct{}

func (brokenRead) Read([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }

func TestFallbackDoesNotRelaxVerification(t *testing.T) {
	data := []byte("trusted")
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	msg := signed(t, priv, sample(data))
	for _, cause := range []string{"primary-signature", "api-signature", "different-tag", "duplicate", "draft", "prerelease", "wrong-size", "pending", "zero-id", "oversize", "cancelled"} {
		t.Run(cause, func(t *testing.T) {
			c := official()
			c.key = pub
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			count := 0
			c.http.Transport = transport(func(r *http.Request) (*http.Response, error) {
				count++
				switch count {
				case 1:
					if cause == "primary-signature" {
						return reply(r, 200, []byte("untrusted")), nil
					}
					if cause == "cancelled" {
						cancel()
					}
					return nil, io.ErrUnexpectedEOF
				case 2:
					a := githubAsset{ID: 42, Name: Manifest, State: "uploaded", Size: int64(len(msg))}
					g := githubRelease{Tag: "v2.1.0", Assets: []githubAsset{a}}
					switch cause {
					case "different-tag":
						g.Tag = "v2.1.1"
					case "duplicate":
						g.Assets = append(g.Assets, a)
					case "draft":
						g.Draft = true
					case "prerelease":
						g.Prerelease = true
					case "wrong-size":
						g.Assets[0].Size++
					case "pending":
						g.Assets[0].State = "pending"
					case "zero-id":
						g.Assets[0].ID = 0
					case "oversize":
						g.Assets[0].Size = maxFeed + 1
					}
					b, _ := json.Marshal(g)
					return reply(r, 200, b), nil
				case 3:
					if cause == "api-signature" {
						return reply(r, 200, bytes.Repeat([]byte{'x'}, len(msg))), nil
					}
					return reply(r, 200, msg), nil
				default:
					t.Fatal("unexpected retry")
					return nil, ErrNetwork
				}
			})
			_, err := c.latest(ctx)
			if err == nil || cause != "cancelled" && !errors.Is(err, ErrInvalid) {
				t.Fatal(cause, err)
			}
			if (cause == "primary-signature" || cause == "cancelled") && count != 1 {
				t.Fatal("must not retry verification or cancellation")
			}
		})
	}
}
