package browser

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"
)

// DefaultManifestURL lists the latest stable Chrome for Testing downloads.
const DefaultManifestURL = "https://googlechromelabs.github.io/chrome-for-testing/last-known-good-versions-with-downloads.json"

const (
	headlessShellKey = "chrome-headless-shell"
	maxArchiveBytes  = 1 << 30 // 1 GiB
)

var versionRE = regexp.MustCompile(`^[0-9]+(\.[0-9]+)*$`)

// CurrentPlatform maps GOOS/GOARCH to a Chrome for Testing platform id.
func CurrentPlatform() (string, error) {
	switch runtime.GOOS + "/" + runtime.GOARCH {
	case "darwin/arm64":
		return "mac-arm64", nil
	case "darwin/amd64":
		return "mac-x64", nil
	case "linux/amd64":
		return "linux64", nil
	case "windows/amd64":
		return "win64", nil
	case "windows/386":
		return "win32", nil
	}
	return "", fmt.Errorf("no Chrome for Testing headless-shell build for %s/%s; set TEEF_CHROMIUM_PATH to a local Chromium", runtime.GOOS, runtime.GOARCH)
}

// Installer downloads Chrome for Testing headless-shell on first use and caches it under Dir.
// The binary is never embedded in teefd.
type Installer struct {
	Dir         string       // cache root (e.g. ~/.teef/browser)
	ManifestURL string       // defaults to DefaultManifestURL
	Platform    string       // defaults to CurrentPlatform()
	Client      *http.Client // defaults to a client with no overall timeout (ctx governs)
	// ExpectedSHA256, when set, must match the downloaded archive. Chrome for Testing
	// publishes no checksums, so by default the archive hash is recorded on first
	// download and the extracted binary is re-verified against it on every start.
	ExpectedSHA256 string
	// ExecPath bypasses the download and uses an existing Chromium binary.
	ExecPath string
	// Logf, when set, reports download start, progress and completion.
	Logf func(format string, args ...any)

	mu       sync.Mutex
	verified string // binary path already verified in this process
}

type installMeta struct {
	Version     string    `json:"version"`
	Platform    string    `json:"platform"`
	URL         string    `json:"url"`
	Binary      string    `json:"binary"` // relative to Dir
	ArchiveSHA  string    `json:"archiveSha256"`
	BinarySHA   string    `json:"binarySha256"`
	InstalledAt time.Time `json:"installedAt"`
}

type manifest struct {
	Channels map[string]struct {
		Version   string                                      `json:"version"`
		Downloads map[string][]struct{ Platform, URL string } `json:"downloads"`
	} `json:"channels"`
}

// Ensure returns the path to a verified headless-shell binary, downloading it if needed.
func (i *Installer) Ensure(ctx context.Context) (string, error) {
	if i.ExecPath != "" {
		return i.ExecPath, nil
	}
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.verified != "" {
		if _, err := os.Stat(i.verified); err == nil {
			return i.verified, nil
		}
		i.verified = ""
	}
	platform := i.Platform
	if platform == "" {
		p, err := CurrentPlatform()
		if err != nil {
			return "", err
		}
		platform = p
	}
	if bin, ok := i.cached(platform); ok {
		i.verified = bin
		return bin, nil
	}
	bin, err := i.install(ctx, platform)
	if err != nil {
		return "", err
	}
	i.verified = bin
	return bin, nil
}

func (i *Installer) metaPath() string { return filepath.Join(i.Dir, "current.json") }

func (i *Installer) logf(format string, args ...any) {
	if i.Logf != nil {
		i.Logf(format, args...)
	}
}

// InstallInfo describes the Chromium the installer has cached.
type InstallInfo struct {
	Version     string
	Platform    string
	Binary      string // absolute path
	InstalledAt time.Time
}

// Installed reports the cached Chromium without downloading it or re-hashing the binary.
func (i *Installer) Installed() (InstallInfo, bool) {
	raw, err := os.ReadFile(i.metaPath())
	if err != nil {
		return InstallInfo{}, false
	}
	var m installMeta
	if json.Unmarshal(raw, &m) != nil || m.Binary == "" {
		return InstallInfo{}, false
	}
	bin := filepath.Join(i.Dir, filepath.FromSlash(m.Binary))
	if _, err := os.Stat(bin); err != nil {
		return InstallInfo{}, false
	}
	return InstallInfo{Version: m.Version, Platform: m.Platform, Binary: bin, InstalledAt: m.InstalledAt}, true
}

// cached returns the installed binary if its checksum still matches the recorded one.
func (i *Installer) cached(platform string) (string, bool) {
	raw, err := os.ReadFile(i.metaPath())
	if err != nil {
		return "", false
	}
	var m installMeta
	if json.Unmarshal(raw, &m) != nil || m.Platform != platform || m.Binary == "" {
		return "", false
	}
	bin := filepath.Join(i.Dir, filepath.FromSlash(m.Binary))
	sum, err := fileSHA256(bin)
	if err != nil || sum != m.BinarySHA {
		return "", false
	}
	return bin, true
}

func (i *Installer) client() *http.Client {
	if i.Client != nil {
		return i.Client
	}
	return &http.Client{}
}

func (i *Installer) install(ctx context.Context, platform string) (string, error) {
	version, url, err := i.resolve(ctx, platform)
	if err != nil {
		return "", err
	}
	i.logf("downloading Chromium headless-shell %s for %s (about 100 MB)...", version, platform)
	if err := os.MkdirAll(i.Dir, 0o755); err != nil {
		return "", fmt.Errorf("create browser cache dir: %w", err)
	}
	archive, archiveSHA, err := i.download(ctx, url)
	if err != nil {
		return "", err
	}
	defer os.Remove(archive)
	if want := strings.ToLower(strings.TrimSpace(i.ExpectedSHA256)); want != "" && want != archiveSHA {
		return "", fmt.Errorf("chromium archive checksum mismatch: got %s, want %s", archiveSHA, want)
	}

	final := filepath.Join(i.Dir, version+"-"+platform)
	partial := final + ".partial"
	_ = os.RemoveAll(partial)
	if err := unzip(archive, partial); err != nil {
		_ = os.RemoveAll(partial)
		return "", fmt.Errorf("extract chromium: %w", err)
	}
	_ = os.RemoveAll(final)
	if err := os.Rename(partial, final); err != nil {
		return "", fmt.Errorf("install chromium: %w", err)
	}
	bin, err := findBinary(final)
	if err != nil {
		return "", err
	}
	if err := os.Chmod(bin, 0o755); err != nil {
		return "", fmt.Errorf("chmod chromium: %w", err)
	}
	binSHA, err := fileSHA256(bin)
	if err != nil {
		return "", err
	}
	rel, _ := filepath.Rel(i.Dir, bin)
	meta, _ := json.MarshalIndent(installMeta{
		Version: version, Platform: platform, URL: url, Binary: filepath.ToSlash(rel),
		ArchiveSHA: archiveSHA, BinarySHA: binSHA, InstalledAt: time.Now().UTC(),
	}, "", "  ")
	tmp := i.metaPath() + ".tmp"
	if err := os.WriteFile(tmp, meta, 0o644); err != nil {
		return "", fmt.Errorf("write chromium metadata: %w", err)
	}
	if err := os.Rename(tmp, i.metaPath()); err != nil {
		return "", fmt.Errorf("write chromium metadata: %w", err)
	}
	i.logf("Chromium %s ready at %s", version, bin)
	return bin, nil
}

func (i *Installer) resolve(ctx context.Context, platform string) (version, url string, err error) {
	manifestURL := i.ManifestURL
	if manifestURL == "" {
		manifestURL = DefaultManifestURL
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, manifestURL, nil)
	if err != nil {
		return "", "", err
	}
	resp, err := i.client().Do(req)
	if err != nil {
		return "", "", fmt.Errorf("fetch chrome-for-testing manifest: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", "", fmt.Errorf("fetch chrome-for-testing manifest: HTTP %d", resp.StatusCode)
	}
	var m manifest
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&m); err != nil {
		return "", "", fmt.Errorf("decode chrome-for-testing manifest: %w", err)
	}
	stable, ok := m.Channels["Stable"]
	if !ok {
		return "", "", errors.New("chrome-for-testing manifest has no Stable channel")
	}
	// The version names the install dir, so it must not be able to escape Dir.
	if !versionRE.MatchString(stable.Version) {
		return "", "", fmt.Errorf("chrome-for-testing manifest has invalid version %q", stable.Version)
	}
	for _, d := range stable.Downloads[headlessShellKey] {
		if d.Platform != platform {
			continue
		}
		// No checksum is published, so TLS is the only integrity check.
		if !strings.HasPrefix(d.URL, "https://") {
			return "", "", fmt.Errorf("refusing non-https chromium download %q", d.URL)
		}
		return stable.Version, d.URL, nil
	}
	return "", "", fmt.Errorf("no %s download for platform %s", headlessShellKey, platform)
}

// download streams url to a temp file inside Dir, returning its path and SHA-256.
func (i *Installer) download(ctx context.Context, url string) (path, sum string, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", "", err
	}
	resp, err := i.client().Do(req)
	if err != nil {
		return "", "", fmt.Errorf("download chromium: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", "", fmt.Errorf("download chromium: HTTP %d", resp.StatusCode)
	}
	f, err := os.CreateTemp(i.Dir, "download-*.zip")
	if err != nil {
		return "", "", err
	}
	h := sha256.New()
	var body io.Reader = io.LimitReader(resp.Body, maxArchiveBytes+1)
	if i.Logf != nil && resp.ContentLength > 0 {
		body = &progressReader{r: body, total: resp.ContentLength, logf: i.Logf}
	}
	n, err := io.Copy(io.MultiWriter(f, h), body)
	cerr := f.Close()
	if err == nil {
		err = cerr
	}
	if err == nil && n > maxArchiveBytes {
		err = errors.New("chromium archive exceeds size limit")
	}
	if err != nil {
		_ = os.Remove(f.Name())
		return "", "", fmt.Errorf("download chromium: %w", err)
	}
	return f.Name(), hex.EncodeToString(h.Sum(nil)), nil
}

// progressReader logs the download at 25%, 50% and 75%.
type progressReader struct {
	r     io.Reader
	total int64
	read  int64
	next  int64 // next percentage to report
	logf  func(format string, args ...any)
}

func (p *progressReader) Read(b []byte) (int, error) {
	n, err := p.r.Read(b)
	p.read += int64(n)
	if p.next == 0 {
		p.next = 25
	}
	for p.next < 100 && p.read*100 >= p.total*p.next {
		p.logf("Chromium download %d%% (%d of %d MB)", p.next, p.read>>20, p.total>>20)
		p.next += 25
	}
	return n, err
}

func fileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// unzip extracts src into dst, rejecting entries that escape dst.
func unzip(src, dst string) error {
	zr, err := zip.OpenReader(src)
	if err != nil {
		return err
	}
	defer zr.Close()
	root := filepath.Clean(dst) + string(os.PathSeparator)
	for _, zf := range zr.File {
		target := filepath.Join(dst, zf.Name)
		if !strings.HasPrefix(target, root) {
			return fmt.Errorf("illegal path in archive: %s", zf.Name)
		}
		if zf.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		if err := extractFile(zf, target); err != nil {
			return err
		}
	}
	return nil
}

func extractFile(zf *zip.File, target string) error {
	rc, err := zf.Open()
	if err != nil {
		return err
	}
	defer rc.Close()
	mode := zf.Mode().Perm()
	if mode == 0 {
		mode = 0o644
	}
	out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, rc); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}

func findBinary(root string) (string, error) {
	name := headlessShellKey
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	var found string
	_ = filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() && d.Name() == name && found == "" {
			found = p
		}
		return nil
	})
	if found == "" {
		return "", fmt.Errorf("%s not found in downloaded archive", name)
	}
	return found, nil
}
