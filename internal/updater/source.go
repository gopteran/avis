package updater

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

// Release is a published GitHub release.
type Release struct {
	Tag       string
	Published time.Time
	Assets    map[string]string // name -> download URL
}

// Source lists releases and downloads assets.
type Source interface {
	Releases(ctx context.Context) ([]Release, error)
	Fetch(ctx context.Context, url string) ([]byte, error)
}

// maxAsset caps a download; an avis binary is a few tens of MB.
const maxAsset = 200 << 20

// GitHub is a Source backed by the GitHub REST API.
type GitHub struct {
	Repo    string // "owner/name"
	BaseURL string // default https://api.github.com
	Client  *http.Client
}

func (g *GitHub) client() *http.Client {
	if g.Client != nil {
		return g.Client
	}
	return &http.Client{Timeout: 5 * time.Minute}
}

func (g *GitHub) get(ctx context.Context, url, accept string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", accept)
	req.Header.Set("User-Agent", "avis-updater")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	resp, err := g.client().Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("GET %s: %s", url, resp.Status)
	}
	return resp, nil
}

// Releases returns the published, non-draft, non-prerelease releases.
func (g *GitHub) Releases(ctx context.Context) ([]Release, error) {
	base := g.BaseURL
	if base == "" {
		base = "https://api.github.com"
	}
	resp, err := g.get(ctx, fmt.Sprintf("%s/repos/%s/releases?per_page=50", base, g.Repo), "application/vnd.github+json")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var raw []struct {
		Tag        string    `json:"tag_name"`
		Draft      bool      `json:"draft"`
		Prerelease bool      `json:"prerelease"`
		Published  time.Time `json:"published_at"`
		Assets     []struct {
			Name string `json:"name"`
			URL  string `json:"browser_download_url"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 10<<20)).Decode(&raw); err != nil {
		return nil, fmt.Errorf("decode releases: %w", err)
	}
	var out []Release
	for _, r := range raw {
		if r.Draft || r.Prerelease {
			continue
		}
		rel := Release{Tag: r.Tag, Published: r.Published, Assets: map[string]string{}}
		for _, a := range r.Assets {
			rel.Assets[a.Name] = a.URL
		}
		out = append(out, rel)
	}
	return out, nil
}

// Fetch downloads one asset.
func (g *GitHub) Fetch(ctx context.Context, url string) ([]byte, error) {
	resp, err := g.get(ctx, url, "application/octet-stream")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxAsset+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxAsset {
		return nil, fmt.Errorf("%s: larger than %d bytes", url, maxAsset)
	}
	return data, nil
}
