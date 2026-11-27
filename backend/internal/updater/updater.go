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
	"os/exec"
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
	GHBinary   string // optional override for gh CLI binary path (defaults to "gh")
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

	ghBin := opts.GHBinary
	if ghBin == "" {
		ghBin = "gh"
	}

	usedGH := false
	rel, err := fetchRelease(ctx, client, opts.APIBaseURL, opts.Repo, opts.Version)
	if err != nil {
		if ghRel, ghErr := fetchReleaseViaGH(ctx, ghBin, opts.Repo, opts.Version); ghErr == nil {
			rel = ghRel
			usedGH = true
		} else {
			return Result{}, fmt.Errorf("%w (gh fallback also failed: %v)", err, ghErr)
		}
	}

	ext := ""
	if runtime.GOOS == "windows" {
		ext = ".exe"
	}
	wantCandidates := []string{
		fmt.Sprintf("%s_%s_%s%s", opts.BinaryName, runtime.GOOS, runtime.GOARCH, ext),
		fmt.Sprintf("%s-%s-%s%s", opts.BinaryName, runtime.GOOS, runtime.GOARCH, ext),
	}

	var assetName, assetURL, checksumName, checksumURL string
	for _, a := range rel.Assets {
		if a.Name == "checksums.txt" || a.Name == "SHA256SUMS" {
			checksumName = a.Name
			checksumURL = a.BrowserDownloadURL
		}
		for _, cand := range wantCandidates {
			if a.Name == cand {
				assetName = a.Name
				assetURL = a.BrowserDownloadURL
			}
		}
	}
	if assetName == "" {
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

	fetchAsset := func(name, url string) ([]byte, error) {
		if !usedGH && url != "" {
			data, dlErr := downloadBytes(ctx, client, url)
			if dlErr == nil {
				return data, nil
			}
			if ghData, ghErr := downloadAssetViaGH(ctx, ghBin, opts.Repo, rel.TagName, name); ghErr == nil {
				usedGH = true
				return ghData, nil
			}
			return nil, dlErr
		}
		return downloadAssetViaGH(ctx, ghBin, opts.Repo, rel.TagName, name)
	}

	binBytes, err := fetchAsset(assetName, assetURL)
	if err != nil {
		return Result{}, fmt.Errorf("download %s: %w", assetName, err)
	}

	if checksumName != "" {
		if csBytes, err := fetchAsset(checksumName, checksumURL); err == nil {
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
		if tok := githubToken(); tok != "" {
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

func githubToken() string {
	if tok := strings.TrimSpace(os.Getenv("GITHUB_TOKEN")); tok != "" {
		return tok
	}
	return strings.TrimSpace(os.Getenv("GH_TOKEN"))
}

func fetchReleaseViaGH(ctx context.Context, ghBin, repo, ver string) (*ghRelease, error) {
	path, err := exec.LookPath(ghBin)
	if err != nil {
		return nil, fmt.Errorf("gh CLI not found in PATH")
	}
	var tags []string
	if strings.TrimSpace(ver) == "" {
		tags = []string{""}
	} else {
		clean := strings.TrimSpace(ver)
		tags = []string{clean}
		if !strings.HasPrefix(clean, "v") {
			tags = append(tags, "v"+clean)
		}
	}
	var lastErr error
	for _, tag := range tags {
		args := []string{"release", "view"}
		if tag != "" {
			args = append(args, tag)
		}
		args = append(args, "--repo", repo, "--json", "tagName,assets")
		out, err := exec.CommandContext(ctx, path, args...).CombinedOutput()
		if err != nil {
			lastErr = fmt.Errorf("gh release view: %v (%s)", err, strings.TrimSpace(string(out)))
			continue
		}
		var parsed struct {
			TagName string `json:"tagName"`
			Assets  []struct {
				Name string `json:"name"`
				URL  string `json:"url"`
			} `json:"assets"`
		}
		if err := json.Unmarshal(out, &parsed); err != nil {
			return nil, fmt.Errorf("parse gh release output: %w", err)
		}
		rel := &ghRelease{TagName: parsed.TagName}
		for _, a := range parsed.Assets {
			rel.Assets = append(rel.Assets, struct {
				Name               string `json:"name"`
				BrowserDownloadURL string `json:"browser_download_url"`
			}{
				Name:               a.Name,
				BrowserDownloadURL: a.URL,
			})
		}
		return rel, nil
	}
	return nil, lastErr
}

func downloadAssetViaGH(ctx context.Context, ghBin, repo, tag, assetName string) ([]byte, error) {
	path, err := exec.LookPath(ghBin)
	if err != nil {
		return nil, fmt.Errorf("gh CLI not found in PATH")
	}
	tmpDir, err := os.MkdirTemp("", "teef-gh-dl-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmpDir)

	args := []string{"release", "download", tag, "--repo", repo, "--pattern", assetName, "--dir", tmpDir, "--clobber"}
	if out, err := exec.CommandContext(ctx, path, args...).CombinedOutput(); err != nil {
		return nil, fmt.Errorf("gh release download %s: %v (%s)", assetName, err, strings.TrimSpace(string(out)))
	}
	return os.ReadFile(filepath.Join(tmpDir, assetName))
}

func downloadBytes(ctx context.Context, client *http.Client, u string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "teef-updater/"+version.Version)
	if tok := githubToken(); tok != "" {
		req.Header.Set("Authorization", "Bearer "+tok)
	}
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
