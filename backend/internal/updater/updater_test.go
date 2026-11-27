package updater

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

type mockRoundTripper func(*http.Request) (*http.Response, error)

func (m mockRoundTripper) RoundTrip(r *http.Request) (*http.Response, error) { return m(r) }

func TestUpdaterPinnedVersionAndChecksum(t *testing.T) {
	dir := t.TempDir()
	binPath := filepath.Join(dir, "teef")
	if err := os.WriteFile(binPath, []byte("old-binary"), 0o755); err != nil {
		t.Fatal(err)
	}

	newPayload := []byte("new-teef-v1.2.3-binary")
	sum := sha256.Sum256(newPayload)
	ext := ""
	if runtime.GOOS == "windows" {
		ext = ".exe"
	}
	assetName := fmt.Sprintf("teef_%s_%s%s", runtime.GOOS, runtime.GOARCH, ext)
	checksums := fmt.Sprintf("%s  %s\n", hex.EncodeToString(sum[:]), assetName)

	relJSON, _ := json.Marshal(map[string]any{
		"tag_name": "v1.2.3",
		"assets": []map[string]string{
			{"name": assetName, "browser_download_url": "https://downloads.test/" + assetName},
			{"name": "checksums.txt", "browser_download_url": "https://downloads.test/checksums.txt"},
		},
	})

	client := &http.Client{
		Transport: mockRoundTripper(func(r *http.Request) (*http.Response, error) {
			switch {
			case strings.HasSuffix(r.URL.Path, "/releases/tags/v1.2.3"):
				return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(relJSON)), Header: make(http.Header)}, nil
			case strings.HasSuffix(r.URL.Path, "/"+assetName):
				return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(newPayload)), Header: make(http.Header)}, nil
			case strings.HasSuffix(r.URL.Path, "/checksums.txt"):
				return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader([]byte(checksums))), Header: make(http.Header)}, nil
			default:
				return &http.Response{StatusCode: 404, Body: io.NopCloser(strings.NewReader("not found")), Header: make(http.Header)}, nil
			}
		}),
	}

	res, err := Run(context.Background(), Options{
		BinaryName: "teef",
		Version:    "1.2.3", // tests automatic v-prefix fallback
		Repo:       "ayyshim/teef",
		TargetPath: binPath,
		APIBaseURL: "https://api.test",
		HTTPClient: client,
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}
	if !res.Updated || res.TargetVersion != "v1.2.3" {
		t.Fatalf("unexpected result: %+v", res)
	}
	got, _ := os.ReadFile(binPath)
	if string(got) != string(newPayload) {
		t.Fatalf("binary content mismatch: got %q", string(got))
	}
}

func TestUpdaterFallsBackToGHCLIOnHTTPFailure(t *testing.T) {
	dir := t.TempDir()
	binPath := filepath.Join(dir, "teef")
	if err := os.WriteFile(binPath, []byte("old-binary"), 0o755); err != nil {
		t.Fatal(err)
	}

	newPayload := []byte("new-teef-via-gh-v2.0.0")
	sum := sha256.Sum256(newPayload)
	ext := ""
	if runtime.GOOS == "windows" {
		ext = ".exe"
	}
	assetName := fmt.Sprintf("teef_%s_%s%s", runtime.GOOS, runtime.GOARCH, ext)
	checksums := fmt.Sprintf("%s  %s\n", hex.EncodeToString(sum[:]), assetName)

	fixtureDir := filepath.Join(dir, "fixtures")
	_ = os.MkdirAll(fixtureDir, 0o755)
	_ = os.WriteFile(filepath.Join(fixtureDir, assetName), newPayload, 0o755)
	_ = os.WriteFile(filepath.Join(fixtureDir, "checksums.txt"), []byte(checksums), 0o644)

	ghScript := filepath.Join(dir, "fake-gh")
	scriptBody := fmt.Sprintf(`#!/bin/sh
if [ "$1" = "release" ] && [ "$2" = "view" ]; then
  printf '{"tagName":"v2.0.0","assets":[{"name":"%s","url":"https://private.test/%s"},{"name":"checksums.txt","url":"https://private.test/checksums.txt"}]}\n'
  exit 0
fi
if [ "$1" = "release" ] && [ "$2" = "download" ]; then
  pattern=""
  outdir=""
  while [ $# -gt 0 ]; do
    case "$1" in
      --pattern) pattern="$2"; shift 2 ;;
      --dir) outdir="$2"; shift 2 ;;
      *) shift ;;
    esac
  done
  cp "%s/$pattern" "$outdir/$pattern"
  exit 0
fi
exit 1
`, assetName, assetName, fixtureDir)
	if err := os.WriteFile(ghScript, []byte(scriptBody), 0o755); err != nil {
		t.Fatal(err)
	}

	// HTTP always returns 404 (simulating a private GitHub repo without GITHUB_TOKEN)
	client := &http.Client{
		Transport: mockRoundTripper(func(_ *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: 404,
				Body:       io.NopCloser(strings.NewReader(`{"message":"Not Found"}`)),
				Header:     make(http.Header),
			}, nil
		}),
	}

	res, err := Run(context.Background(), Options{
		BinaryName: "teef",
		Repo:       "ayyshim/teef",
		TargetPath: binPath,
		APIBaseURL: "https://api.test",
		HTTPClient: client,
		GHBinary:   ghScript,
	})
	if err != nil {
		t.Fatalf("Run with gh fallback failed: %v", err)
	}
	if !res.Updated || res.TargetVersion != "v2.0.0" {
		t.Fatalf("unexpected result: %+v", res)
	}
	got, _ := os.ReadFile(binPath)
	if string(got) != string(newPayload) {
		t.Fatalf("binary content mismatch: got %q", string(got))
	}
}
