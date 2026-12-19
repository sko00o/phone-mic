package update

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

const apiBase = "https://api.github.com/repos/" + Repository + "/releases/"

// The API is an alternate route to the same official assets. Never follow a
// URL supplied by metadata. Only take numeric IDs, sizes and the stable tag.
type githubAsset struct {
	ID    int64
	Size  int64
	Name  string
	State string
}

func (a githubAsset) endpoint() string { return fmt.Sprintf("%sassets/%d", apiBase, a.ID) }

type githubRelease struct {
	Tag        string `json:"tag_name"`
	Draft      bool
	Prerelease bool
	Assets     []githubAsset
}

func (r githubRelease) find(name string, limit int64) (githubAsset, error) {
	var found githubAsset
	for _, a := range r.Assets {
		if a.Name != name {
			continue
		}
		if found.ID != 0 || a.State != "uploaded" || a.ID <= 0 || a.Size <= 0 || a.Size > limit {
			return githubAsset{}, ErrInvalid
		}
		found = a
	}
	if found.ID == 0 {
		return githubAsset{}, ErrInvalid
	}
	return found, nil
}

func (c client) metadata(ctx context.Context, version string) (githubRelease, error) {
	path := "latest"
	if version != "" {
		if !stable.MatchString(version) {
			return githubRelease{}, ErrInvalid
		}
		path = "tags/v" + version
	}
	var r githubRelease
	var b bytes.Buffer
	if _, err := c.fetch(ctx, apiBase+path, 1<<19, &b); err != nil {
		return r, err
	}
	if json.Unmarshal(b.Bytes(), &r) != nil || r.Draft || r.Prerelease || !strings.HasPrefix(r.Tag, "v") ||
		!stable.MatchString(strings.TrimPrefix(r.Tag, "v")) || (version != "" && r.Tag != "v"+version) {
		return githubRelease{}, ErrInvalid
	}
	return r, nil
}

func (c client) latestViaAPI(ctx context.Context) (Release, error) {
	ctx, cancel := context.WithTimeout(ctx, 35*time.Second)
	defer cancel()
	meta, err := c.metadata(ctx, "")
	if err != nil {
		return Release{}, err
	}
	a, err := meta.find(Manifest, maxFeed)
	if err != nil {
		return Release{}, err
	}
	var b bytes.Buffer
	n, err := c.fetch(ctx, a.endpoint(), a.Size, &b)
	if err != nil {
		return Release{}, err
	}
	r, err := decode(b.Bytes(), c.key)
	if err != nil || n != a.Size || meta.Tag != "v"+r.Version {
		return Release{}, ErrInvalid
	}
	r.alternate = &meta
	return r, nil
}
