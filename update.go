package main

import (
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"sync"
	"time"

	"golang.org/x/mod/semver"
)

//go:embed package.json
var packageInfo []byte

func currentTag() string {
	var p struct{ Version string }
	if json.Unmarshal(packageInfo, &p) != nil || !stable.MatchString("v"+p.Version) {
		panic("version manquante")
	}
	return "v" + p.Version
}

const (
	latestURL   = "https://api.github.com/repos/" + repository + "/releases/latest"
	releasesURL = "https://github.com/" + repository + "/releases/download/"
	proofFile   = "Velox.sigstore.json"
	maxExe      = 96 << 20
	maxProof    = 512 << 10
)

var (
	stable       = regexp.MustCompile(`^v(0|[1-9][0-9]{0,7})\.(0|[1-9][0-9]{0,7})\.(0|[1-9][0-9]{0,7})$`)
	revision     = regexp.MustCompile(`^[a-f0-9]{40}$`)
	errInvalid   = errors.New("invalid release")
	errSignature = errors.New("invalid provenance")
)

type releaseAsset struct {
	Name   string
	Size   int64
	Digest string
	State  string
}
type updateRelease struct {
	Tag        string `json:"tag_name"`
	Commit     string `json:"target_commitish"`
	Draft      bool
	Prerelease bool
	Assets     []releaseAsset
}
type candidate struct {
	tag, commit string
	size        int64
	digest      [32]byte
}
type updateService struct {
	client  *http.Client
	mu      sync.Mutex
	offer   candidate
	replace func([]byte, string) error
	quit    func()
}

func redirect(req *http.Request, via []*http.Request) error {
	if len(via) != 1 || via[0].URL.Host != "github.com" || req.URL.Scheme != "https" || req.URL.User != nil || req.URL.Host != "release-assets.githubusercontent.com" {
		return errInvalid
	}
	return nil
}

func (u *updateService) fetch(ctx context.Context, url string, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Velox-Windows")
	if url == latestURL {
		req.Header.Set("Accept", "application/vnd.github+json")
	}
	resp, err := u.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("github: %d", resp.StatusCode)
	}
	if resp.ContentLength > limit {
		return nil, errInvalid
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(body)) > limit {
		return nil, errInvalid
	}
	return body, nil
}

func parseRelease(body []byte, current string) (candidate, error) {
	var r updateRelease
	if json.Unmarshal(body, &r) != nil || r.Draft || r.Prerelease || !stable.MatchString(r.Tag) {
		return candidate{}, errInvalid
	}
	if semver.Compare(r.Tag, current) <= 0 {
		return candidate{}, nil
	}
	if !revision.MatchString(r.Commit) {
		return candidate{}, errInvalid
	}
	out := candidate{tag: r.Tag, commit: r.Commit}
	proof := false
	for _, asset := range r.Assets {
		switch asset.Name {
		case "Velox.exe":
			if out.size != 0 || asset.State != "uploaded" || asset.Size <= 0 || asset.Size > maxExe || len(asset.Digest) != 71 || asset.Digest[:7] != "sha256:" {
				return candidate{}, errInvalid
			}
			if _, err := hex.Decode(out.digest[:], []byte(asset.Digest[7:])); err != nil {
				return candidate{}, errInvalid
			}
			out.size = asset.Size
		case proofFile:
			if proof || asset.State != "uploaded" || asset.Size <= 0 || asset.Size > maxProof {
				return candidate{}, errInvalid
			}
			proof = true
		}
	}
	if !proof || out.size == 0 {
		return candidate{}, errInvalid
	}
	return out, nil
}

// Only the tag is exposed to the UI. Neither URLs, digests nor paths are
// accepted from JavaScript, and an offer cannot be switched after confirmation.
func (d *Desktop) CheckUpdate() (string, error) {
	u := d.updates
	if u == nil || !u.mu.TryLock() {
		return "", errors.New("indisponible")
	}
	defer u.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	u.offer = candidate{}
	body, err := u.fetch(ctx, latestURL, 1<<20)
	if err != nil {
		return "", err
	}
	u.offer, err = parseRelease(body, currentTag())
	return u.offer.tag, err
}

func (u *updateService) download(c candidate) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	base := releasesURL + c.tag + "/"
	raw, err := u.fetch(ctx, base+proofFile, maxProof)
	if err != nil {
		return nil, err
	}
	// Authenticate the expected digest and version before fetching the executable.
	if err = verifyBuild(raw, c.tag, c.commit, c.digest); err != nil {
		return nil, fmt.Errorf("%w: %v", errSignature, err)
	}
	data, err := u.fetch(ctx, base+"Velox.exe", c.size)
	if err != nil {
		return nil, err
	}
	if int64(len(data)) != c.size || sha256.Sum256(data) != c.digest {
		return nil, errSignature
	}
	return data, nil
}

func (d *Desktop) InstallUpdate(tag string) string {
	u := d.updates
	if u == nil || !u.mu.TryLock() {
		return "busy"
	}
	defer u.mu.Unlock()
	if u.offer.tag != tag || !stable.MatchString(tag) || semver.Compare(tag, currentTag()) <= 0 {
		return "stale"
	}
	s := d.s
	s.Lock()
	if s.state.Active || s.closing || s.state.Error == "cleanup" || d.updating {
		s.Unlock()
		return "busy"
	}
	d.updating = true
	s.Unlock()
	data, err := u.download(u.offer)
	s.Lock()
	defer s.Unlock()
	if err != nil || s.closing || s.state.Active {
		d.updating = false
		if errors.Is(err, errSignature) {
			return "signature"
		}
		return "download"
	}
	if err = u.replace(data, releasesURL+tag+"/Velox.exe"); err != nil {
		d.updating = false
		if errors.Is(err, errRestore) {
			return "restore"
		}
		return "install"
	}
	u.offer = candidate{}
	// Keep Start blocked between file replacement and the actual window close.
	go u.quit()
	return "installed"
}
