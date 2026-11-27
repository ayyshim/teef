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
