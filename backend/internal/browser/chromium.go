// Package browser runs a managed headless Chromium for agent pods and the
// human-handoff protocol. Chromium is never embedded in the teefd binary: it is
// downloaded on first use, checksum-verified and cached per platform.
package browser

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

// Pinned Chrome for Testing build. Google publishes no checksums for these
// archives, so the SHA-256 of every supported platform is pinned here.
const pinnedVersion = "158.0.8127.88"

const downloadBase = "https://storage.googleapis.com/chrome-for-testing-public/"

var pinnedSHA256 = map[string]string{
	"linux-arm64": "9f89b7ef6574e4bbf6ddda9f17f1fab5626e93d6f7d852653232d0d3554df975",
	"linux64":     "63401333cc587645bfaeea7f0c90958b327d249251e23954a47f30112ca23d5b",
	"mac-arm64":   "69320f6869c4defbbdac8b8fa83aef65dc63975e83bbd06899b75dbea5c464b3",
	"mac-x64":     "dc1ac31965cb2ec7794aed8c66127aceea304ae15353cd56fc4b8bde44091548",
	"win32":       "936ad5e7f530bdd66b7261d0a2ceed76b057d429cf31b770a95fd903a7969856",
	"win64":       "e935ea2d4633495b5e9ab7bc66bcd982806329c0ee9ecbafc1ac9596a3b34cdb",
}

// maxArchiveBytes bounds a download so a bad server cannot fill the disk.
const maxArchiveBytes = 512 << 20

// Download describes one platform archive.
type Download struct {
	URL    string
	SHA256 string
}

// Manager downloads and caches Chromium under Dir/chromium/<version>-<platform>.
type Manager struct {
	Dir       string
	Version   string
	Downloads map[string]Download // keyed by Chrome for Testing platform name
	Client    *http.Client

	retries int // download attempts; 0 means the default of 3
	mu      sync.Mutex
}

// NewManager returns a manager using the pinned Chromium build, caching under dir.
func NewManager(dir string) *Manager {
	m := &Manager{Dir: dir, Version: pinnedVersion, Downloads: map[string]Download{}}
	for platform, sum := range pinnedSHA256 {
		m.Downloads[platform] = Download{
			URL:    fmt.Sprintf("%s%s/%s/chrome-headless-shell-%s.zip", downloadBase, pinnedVersion, platform, platform),
			SHA256: sum,
		}
	}
	return m
}

// Platform maps the running OS/arch to a Chrome for Testing platform name.
func Platform() (string, error) {
	switch runtime.GOOS + "/" + runtime.GOARCH {
	case "darwin/arm64":
		return "mac-arm64", nil
	case "darwin/amd64":
		return "mac-x64", nil
	case "linux/amd64":
		return "linux64", nil
	case "linux/arm64":
		return "linux-arm64", nil
	case "windows/amd64":
		return "win64", nil
	case "windows/386":
		return "win32", nil
	}
	return "", fmt.Errorf("no managed Chromium build for %s/%s", runtime.GOOS, runtime.GOARCH)
}

func execName() string {
	if runtime.GOOS == "windows" {
		return "chrome-headless-shell.exe"
	}
	return "chrome-headless-shell"
}

// Ensure returns the path to the headless-shell binary, downloading it on first
// use. TEEF_CHROMIUM_PATH overrides everything with a user-supplied binary.
func (m *Manager) Ensure(ctx context.Context) (string, error) {
	if p := strings.TrimSpace(os.Getenv("TEEF_CHROMIUM_PATH")); p != "" {
		if _, err := os.Stat(p); err != nil {
			return "", fmt.Errorf("TEEF_CHROMIUM_PATH: %w", err)
		}
		return p, nil
	}
	platform, err := Platform()
	if err != nil {
		return "", err
	}
	dl, ok := m.Downloads[platform]
	if !ok {
		return "", fmt.Errorf("no Chromium download configured for %s", platform)
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	root := filepath.Join(m.Dir, "chromium")
	target := filepath.Join(root, m.Version+"-"+platform)
	binary := filepath.Join(target, "chrome-headless-shell-"+platform, execName())
	if info, err := os.Stat(binary); err == nil && !info.IsDir() {
		return binary, nil
	}

	if err := os.MkdirAll(root, 0o755); err != nil {
		return "", fmt.Errorf("create chromium cache: %w", err)
	}
	attempts := m.retries
	if attempts <= 0 {
		attempts = 3
	}
	var lastErr error
	for i := 0; i < attempts; i++ {
		if i > 0 {
			select {
			case <-time.After(time.Duration(1<<i) * time.Second):
			case <-ctx.Done():
				return "", ctx.Err()
			}
		}
		if lastErr = m.install(ctx, dl, root, target); lastErr == nil {
			if _, err := os.Stat(binary); err != nil {
				return "", fmt.Errorf("archive did not contain %s", filepath.Base(binary))
			}
			return binary, nil
		}
		if errors.Is(lastErr, errChecksum) || ctx.Err() != nil {
			break // retrying a bad checksum or a cancelled context cannot help
		}
	}
	return "", fmt.Errorf("install chromium %s (%s): %w", m.Version, platform, lastErr)
}

var errChecksum = errors.New("checksum mismatch")

// install downloads dl into a temp file, verifies it, extracts into a staging
// directory and atomically renames it to target. No partial state is left behind.
func (m *Manager) install(ctx context.Context, dl Download, root, target string) error {
	archive, err := os.CreateTemp(root, "download-*.zip")
	if err != nil {
		return err
	}
	defer os.Remove(archive.Name())
	defer archive.Close()

	sum, err := m.fetch(ctx, dl.URL, archive)
	if err != nil {
		return err
	}
	if !strings.EqualFold(sum, dl.SHA256) {
		return fmt.Errorf("%w: got %s, want %s", errChecksum, sum, dl.SHA256)
	}

	staging, err := os.MkdirTemp(root, "staging-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(staging)
	if err := unzip(archive.Name(), staging); err != nil {
		return err
	}
	_ = os.RemoveAll(target)
	return os.Rename(staging, target)
}

func (m *Manager) fetch(ctx context.Context, url string, dst io.Writer) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	client := m.Client
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Minute}
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("download %s: HTTP %d", url, resp.StatusCode)
	}
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(dst, h), io.LimitReader(resp.Body, maxArchiveBytes+1))
	if err != nil {
		return "", err
	}
	if n > maxArchiveBytes {
		return "", errors.New("download exceeds size limit")
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func unzip(src, dst string) error {
	zr, err := zip.OpenReader(src)
	if err != nil {
		return err
	}
	defer zr.Close()
	base := filepath.Clean(dst) + string(os.PathSeparator)
	for _, f := range zr.File {
		path := filepath.Join(dst, f.Name)
		if !strings.HasPrefix(path, base) {
			return fmt.Errorf("unsafe path in archive: %q", f.Name)
		}
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(path, 0o755); err != nil {
				return err
			}
			continue
		}
		if !f.Mode().IsRegular() {
			continue // skip symlinks and special files
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		if err := extractFile(f, path); err != nil {
			return err
		}
	}
	return nil
}

func extractFile(f *zip.File, path string) error {
	rc, err := f.Open()
	if err != nil {
		return err
	}
	defer rc.Close()
	out, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, f.Mode().Perm()|0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, rc); err != nil { //nolint:gosec // size bounded by the checksummed archive
		out.Close()
		return err
	}
	return out.Close()
}
