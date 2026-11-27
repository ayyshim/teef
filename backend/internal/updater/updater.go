package updater

import (
	"bufio"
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
	"time"

	"github.com/ayyshim/teef/backend/internal/version"
)

const DefaultRepo = "ayyshim/teef"

type Options struct {
	BinaryName string // "teef" or "teefd"
	Version    string // optional tag (e.g. "v1.2.0" or "1.2.0"); empty = latest
	Repo       string // owner/repo
	CheckOnly  bool
	TargetPath string // defaults to current executable
	APIBaseURL string // defaults to https://api.github.com
	HTTPClient *http.Client
}

type Result struct {
	CurrentVersion string
	TargetVersion  string
	AssetName      string
	Updated        bool
	TargetPath     string
}

type ghRelease struct {
	TagName string `json:"tag_name"`
	Assets  []struct {
		Name               string `json:"name"`
		BrowserDownloadURL string `json:"browser_download_url"`
	} `json:"assets"`
}

func Run(ctx context.Context, opts Options) (Result, error) {
	if opts.BinaryName == "" {
		return Result{}, fmt.Errorf("binary name required")
	}
	if opts.Repo == "" {
		opts.Repo = os.Getenv("TEEF_UPDATE_REPO")
		if opts.Repo == "" {
			opts.Repo = DefaultRepo
		}
	}
	if opts.APIBaseURL == "" {
		opts.APIBaseURL = "https://api.github.com"
	}
	client := opts.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 60 * time.Second}
	}

	targetPath := opts.TargetPath
	if targetPath == "" {
		exe, err := os.Executable()
		if err != nil {
			return Result{}, fmt.Errorf("locate executable: %w", err)
		}
		if resolved, err := filepath.EvalSymlinks(exe); err == nil {
			exe = resolved
		}
		targetPath = exe
	}

	rel, err := fetchRelease(ctx, client, opts.APIBaseURL, opts.Repo, opts.Version)
	if err != nil {
		return Result{}, err
	}

	ext := ""
	if runtime.GOOS == "windows" {
		ext = ".exe"
	}
	wantCandidates := []string{
		fmt.Sprintf("%s_%s_%s%s", opts.BinaryName, runtime.GOOS, runtime.GOARCH, ext),
		fmt.Sprintf("%s-%s-%s%s", opts.BinaryName, runtime.GOOS, runtime.GOARCH, ext),
	}

	var assetName, assetURL, checksumURL string
	for _, a := range rel.Assets {
		if a.Name == "checksums.txt" || a.Name == "SHA256SUMS" {
			checksumURL = a.BrowserDownloadURL
		}
		for _, cand := range wantCandidates {
			if a.Name == cand {
				assetName = a.Name
				assetURL = a.BrowserDownloadURL
			}
		}
	}
	if assetURL == "" {
		return Result{}, fmt.Errorf("no release binary matching %s found in release %s", wantCandidates[0], rel.TagName)
	}

	res := Result{
		CurrentVersion: version.Version,
		TargetVersion:  rel.TagName,
		AssetName:      assetName,
		TargetPath:     targetPath,
	}

	if opts.Version == "" && normalizeTag(version.Version) == normalizeTag(rel.TagName) {
		return res, nil
	}
	if opts.CheckOnly {
		return res, nil
	}

	binBytes, err := downloadBytes(ctx, client, assetURL)
	if err != nil {
		return Result{}, fmt.Errorf("download %s: %w", assetName, err)
	}

	if checksumURL != "" {
		if csBytes, err := downloadBytes(ctx, client, checksumURL); err == nil {
			if expected := parseChecksum(string(csBytes), assetName); expected != "" {
				actualSum := sha256.Sum256(binBytes)
				actual := hex.EncodeToString(actualSum[:])
				if !strings.EqualFold(actual, expected) {
					return Result{}, fmt.Errorf("checksum mismatch for %s: got %s, want %s", assetName, actual, expected)
				}
			}
		}
	}

	if err := atomicReplace(targetPath, binBytes); err != nil {
		return Result{}, fmt.Errorf("replace binary %s: %w", targetPath, err)
	}
	res.Updated = true
	return res, nil
}

func fetchRelease(ctx context.Context, client *http.Client, apiBase, repo, ver string) (*ghRelease, error) {
	base := strings.TrimRight(apiBase, "/")
	var urls []string
	if ver == "" {
		urls = []string{fmt.Sprintf("%s/repos/%s/releases/latest", base, repo)}
	} else {
		clean := strings.TrimSpace(ver)
		urls = []string{fmt.Sprintf("%s/repos/%s/releases/tags/%s", base, repo, clean)}
		if !strings.HasPrefix(clean, "v") {
			urls = append(urls, fmt.Sprintf("%s/repos/%s/releases/tags/v%s", base, repo, clean))
		}
	}

	var lastErr error
	for _, u := range urls {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Accept", "application/vnd.github+json")
		req.Header.Set("User-Agent", "teef-updater/"+version.Version)
		if tok := os.Getenv("GITHUB_TOKEN"); tok != "" {
			req.Header.Set("Authorization", "Bearer "+tok)
		}
		resp, err := client.Do(req)
		if err != nil {
			lastErr = err
			continue
		}
		body, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if resp.StatusCode == http.StatusOK {
			var rel ghRelease
			if err := json.Unmarshal(body, &rel); err != nil {
				return nil, err
			}
			return &rel, nil
		}
		lastErr = fmt.Errorf("release lookup %s returned %d: %s", u, resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return nil, lastErr
}

func downloadBytes(ctx context.Context, client *http.Client, u string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "teef-updater/"+version.Version)
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return io.ReadAll(resp.Body)
}

func parseChecksum(content, assetName string) string {
	sc := bufio.NewScanner(strings.NewReader(content))
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) >= 2 && strings.TrimPrefix(fields[1], "*") == assetName {
			return fields[0]
		}
	}
	return ""
}

func normalizeTag(v string) string {
	return strings.TrimPrefix(strings.TrimSpace(v), "v")
}

func atomicReplace(targetPath string, content []byte) error {
	dir := filepath.Dir(targetPath)
	tmp, err := os.CreateTemp(dir, ".teef-update-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	if _, err := tmp.Write(content); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Chmod(0o755); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}

	bakPath := targetPath + ".bak"
	hadOld := false
	if _, err := os.Stat(targetPath); err == nil {
		hadOld = true
		_ = os.Remove(bakPath)
		if err := os.Rename(targetPath, bakPath); err != nil {
			return err
		}
	}
	if err := os.Rename(tmpPath, targetPath); err != nil {
		if hadOld {
			_ = os.Rename(bakPath, targetPath)
		}
		return err
	}
	cleanup = false
	if hadOld {
		_ = os.Remove(bakPath)
	}
	return nil
}
