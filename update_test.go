package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func testMetadata(tag string) updateRelease {
	return updateRelease{Tag: tag, Commit: strings.Repeat("a", 40), Assets: []releaseAsset{
		{Name: "Velox.exe", State: "uploaded", Size: 8, Digest: "sha256:" + strings.Repeat("a", 64)},
		{Name: proofFile, State: "uploaded", Size: 7},
	}}
}

func TestReleasePolicy(t *testing.T) {
	for _, test := range []struct {
		tag                string
		available, invalid bool
	}{
		{"v1.10.0", true, false}, {"v2.0.0", true, false}, {"v1.5.0", false, false}, {"v1.4.99", false, false},
		{"v1.6.0-beta.1", false, true}, {"v1.05.0", false, true}, {"v2.0.0/../etc", false, true}, {"v3", false, true},
	} {
		data, _ := json.Marshal(testMetadata(test.tag))
		offer, err := parseRelease(data, "v1.5.0")
		if (err != nil) != test.invalid || (offer.tag != "") != test.available {
			t.Fatal(test.tag, offer, err)
		}
	}
	for _, change := range []func(*updateRelease){
		func(r *updateRelease) { r.Draft = true }, func(r *updateRelease) { r.Prerelease = true },
		func(r *updateRelease) { r.Commit = "main" }, func(r *updateRelease) { r.Assets = r.Assets[:1] },
		func(r *updateRelease) { r.Assets = append(r.Assets, r.Assets[0]) },
		func(r *updateRelease) { r.Assets[0].Digest = "sha256:abc" },
		func(r *updateRelease) { r.Assets[0].Size = maxExe + 1 },
		func(r *updateRelease) { r.Assets[1].State = "new" },
	} {
		r := testMetadata("v2.0.0")
		change(&r)
		data, _ := json.Marshal(r)
		if _, err := parseRelease(data, "v1.5.0"); err == nil {
			t.Fatal(string(data))
		}
	}
}

func TestReleaseRedirect(t *testing.T) {
	source, _ := http.NewRequest("GET", releasesURL+"v2.0.0/Velox.exe", nil)
	for _, host := range []string{"http://release-assets.githubusercontent.com/", "https://example.org/", "https://release-assets.githubusercontent.com.example.org", "https://user@release-assets.githubusercontent.com/"} {
		u, _ := url.Parse(host)
		if redirect(&http.Request{URL: u}, []*http.Request{source}) == nil {
			t.Fatal(host)
		}
	}
	target, _ := http.NewRequest("GET", "https://release-assets.githubusercontent.com/file", nil)
	if redirect(target, []*http.Request{source}) != nil || redirect(target, []*http.Request{source, target}) == nil {
		t.Fatal("unexpected redirect policy")
	}
}

type updateTransport func(*http.Request) (*http.Response, error)

func (f updateTransport) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestUpdateRejectsForgedProof(t *testing.T) {
	tag := "v99.0.0"
	calls := 0
	u := &updateService{client: &http.Client{Transport: updateTransport(func(req *http.Request) (*http.Response, error) {
		calls++
		var body []byte
		switch req.URL.String() {
		case latestURL:
			body, _ = json.Marshal(testMetadata(tag))
		case releasesURL + tag + "/" + proofFile:
			body = []byte("{}")
		default:
			t.Fatal("unexpected network request", req.URL)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(body))}, nil
	})}}
	d := &Desktop{s: &session{}, updates: u}
	if got, err := d.CheckUpdate(); err != nil || got != tag {
		t.Fatal(got, err)
	}
	if d.InstallUpdate("v99.0.1") != "stale" {
		t.Fatal("version substitution")
	}
	d.s.state.Active = true
	if d.InstallUpdate(tag) != "busy" || calls != 1 {
		t.Fatal("active session")
	}
	d.s.state.Active = false
	if d.InstallUpdate(tag) != "signature" || d.updating || calls != 2 {
		t.Fatal("invalid proof accepted")
	}
}

func TestReplaceUpdate(t *testing.T) {
	for _, fail := range []bool{false, true} {
		original := filepath.Join(t.TempDir(), "Velox.exe")
		if err := os.WriteFile(original, []byte("original"), 0600); err != nil {
			t.Fatal(err)
		}
		move := func(src, dst string) error {
			if fail && strings.HasSuffix(src, ".tmp") {
				return errors.New("simulated failure")
			}
			return os.Rename(src, dst)
		}
		err := replaceFile(original, []byte("updated"), func(string) error { return nil }, move)
		data, _ := os.ReadFile(original)
		if fail && (err == nil || string(data) != "original") {
			t.Fatal("rollback failed")
		}
		if !fail {
			backup, _ := os.ReadFile(original + "." + currentTag() + ".bak")
			if err != nil || string(data) != "updated" || string(backup) != "original" {
				t.Fatal("replace failed", err)
			}
		}
	}
}

func TestOwnFile(t *testing.T) {
	real, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if real, err = filepath.EvalSymlinks(real); err != nil {
		t.Fatal(err)
	}
	if got, err := ownFile(); err != nil || got != real {
		t.Fatal(got, err)
	}
}

// Release check against a real GitHub bundle. No credentials or installation.
func TestSignedDistribution(t *testing.T) {
	dir := os.Getenv("VELOX_VERIFY_DIR")
	if dir == "" {
		t.Skip("requires a release bundle")
	}
	tag, commit := currentTag(), os.Getenv("VELOX_VERIFY_COMMIT")
	readFile := func(name string) []byte {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	exe := readFile("Velox.exe")
	digest := sha256.Sum256(exe)
	proof := readFile(proofFile)
	if err := verifyBuild(proof, tag, commit, digest); err != nil {
		t.Fatal(err)
	}
	if verifyBuild(proof, "v99.99.99", commit, digest) == nil || verifyBuild(proof, tag, "modified", digest) == nil {
		t.Fatal("tag or commit not verified")
	}
	offer := candidate{tag: tag, commit: commit, size: int64(len(exe)), digest: digest}
	u := updateService{client: &http.Client{Transport: updateTransport(func(req *http.Request) (*http.Response, error) {
		var data []byte
		switch req.URL.String() {
		case releasesURL + tag + "/" + proofFile:
			data = proof
		case releasesURL + tag + "/Velox.exe":
			data = exe
		default:
			return nil, fmt.Errorf("unexpected URL")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(data))}, nil
	})}}
	if _, err := u.download(offer); err != nil {
		t.Fatal(err)
	}
	exe[0] ^= 1
	if _, err := u.download(offer); !errors.Is(err, errSignature) {
		t.Fatal("corrupt binary accepted")
	}
}
