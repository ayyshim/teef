package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/ayyshim/teef/backend/internal/browser"
	"github.com/ayyshim/teef/backend/internal/daemon"
	"github.com/ayyshim/teef/backend/internal/domain"
	"github.com/ayyshim/teef/backend/internal/proc"
	"github.com/ayyshim/teef/backend/internal/updater"
	"github.com/ayyshim/teef/backend/internal/version"
	"github.com/google/uuid"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		return
	}
	cmd := os.Args[1]
	args := os.Args[2:]

	switch cmd {
	case "pair":
		cmdPair(args)
	case "share":
		cmdShare(args)
	case "unshare":
		cmdUnshare(args)
	case "start":
		cmdStart(args)
	case "stop":
		cmdStop(args)
	case "logs":
		cmdLogs(args)
	case "status":
		cmdStatus(args)
	case "browser":
		cmdBrowser(args)
	case "update":
		cmdUpdate(args)
	case "version", "-v", "--version":
		fmt.Println(version.Summary("teefd"))
	case "help", "-h", "--help":
		cmdHelp(args)
	default:
		fmt.Fprintf(os.Stderr, "unknown command: %s\n\n", cmd)
		usage()
		os.Exit(1)
	}
}

func usage() {
	fmt.Println(`teefd — Teef Client Device Daemon

Usage:
  teefd <command> [flags]

Commands:
  pair       Pair this device with a Teef Hub using a one-time pairing code
  share      Share a local folder with the paired Teef Hub
  unshare    Stop sharing a local folder with the Teef Hub
  start      Start daemon (detached by default; --foreground to attach)
  stop       Stop detached daemon
  logs       Show recent daemon logs
  status     Show pairing, detected CLIs, shared folders, and daemon status
  browser    Show the managed browser (Chromium download, open sessions) or install it now
  update     Self-update teefd binary (latest or pinned --version)
  version    Print binary version
  help       Show help for teefd or a specific command

Run "teefd help <command>" or "teefd <command> --help" for flags and details.`)
}

func cmdHelp(args []string) {
	if len(args) == 0 {
		usage()
		return
	}
	switch args[0] {
	case "pair":
		cmdPair([]string{"-h"})
	case "share":
		cmdShare([]string{"-h"})
	case "unshare":
		cmdUnshare([]string{"-h"})
	case "start":
		cmdStart([]string{"-h"})
	case "stop":
		cmdStop([]string{"-h"})
	case "logs":
		cmdLogs([]string{"-h"})
	case "status":
		cmdStatus([]string{"-h"})
	case "browser":
		cmdBrowser([]string{"-h"})
	case "update":
		cmdUpdate([]string{"-h"})
	case "version":
		fmt.Println("Usage: teefd version\n\nPrint the current teefd binary version, commit, and build date.")
	case "help":
		usage()
	default:
		fmt.Fprintf(os.Stderr, "unknown command: %s\n\n", args[0])
		usage()
		os.Exit(1)
	}
}

func parseFlags(fs *flag.FlagSet, args []string, header string) bool {
	fs.SetOutput(os.Stdout)
	fs.Usage = func() {
		fmt.Fprintln(os.Stdout, header)
		fmt.Fprintln(os.Stdout, "\nFlags:")
		fs.PrintDefaults()
	}
	err := fs.Parse(args)
	if errors.Is(err, flag.ErrHelp) {
		return false
	}
	if err != nil {
		os.Exit(2)
	}
	return true
}

func daemonProcPaths(cfgPath string) (pidFile, logFile string) {
	if cfgPath == "" || cfgPath == daemon.DefaultConfigPath() {
		return proc.DefaultPaths("teefd")
	}
	base := strings.TrimSuffix(cfgPath, filepath.Ext(cfgPath))
	return base + ".pid", base + ".log"
}

func cmdPair(args []string) {
	fs := flag.NewFlagSet("pair", flag.ContinueOnError)
	hubURL := fs.String("hub", "http://localhost:8080", "Teef Hub URL")
	token := fs.String("token", "", "One-time pairing code from Hub Studio")
	name := fs.String("name", "", "Friendly device name")
	location := fs.String("location", "Local Machine", "Device location label")
	cfgPath := fs.String("config", daemon.DefaultConfigPath(), "Device config file path")
	noStart := fs.Bool("no-start", false, "Save credentials without automatically starting the background daemon")
	if !parseFlags(fs, args, "Usage: teefd pair --hub <url> --token <code> [flags]\n\nPair this device with a Teef Hub using a one-time pairing code (automatically starts teefd unless --no-start).") {
		return
	}

	if strings.TrimSpace(*token) == "" {
		log.Fatal("[teefd] --token is required")
	}

	cfg, err := daemon.LoadConfig(*cfgPath)
	if err != nil {
		log.Fatalf("[teefd] load config: %v", err)
	}
	if *name != "" {
		cfg.DeviceName = *name
	}
	if cfg.DeviceName == "" {
		cfg.DeviceName = cfg.Hostname
	}
	cfg.Location = *location
	cfg.HubURL = strings.TrimRight(*hubURL, "/")

	adapters := daemon.BuiltinAdapters(daemon.LoadCustomAdapters(""))
	clis := daemon.DetectInstalledCLIs(adapters)

	reqBody, _ := json.Marshal(map[string]any{
		"token":         strings.TrimSpace(*token),
		"name":          cfg.DeviceName,
		"hostname":      cfg.Hostname,
		"os":            cfg.OS,
		"location":      cfg.Location,
		"installedClis": clis,
		"directories":   cfg.SharedDirs,
	})

	resp, err := http.Post(cfg.HubURL+"/api/devices/pair", "application/json", bytes.NewReader(reqBody))
	if err != nil {
		log.Fatalf("[teefd] pair request failed: %v", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		log.Fatalf("[teefd] pair rejected (%d): %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}

	var parsed struct {
		Device      domain.ClientDevice `json:"device"`
		DeviceToken string              `json:"deviceToken"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil || parsed.DeviceToken == "" {
		log.Fatalf("[teefd] invalid pair response: %s", string(raw))
	}

	cfg.DeviceID = parsed.Device.ID
	cfg.DeviceToken = parsed.DeviceToken
	if err := daemon.SaveConfig(*cfgPath, cfg); err != nil {
		log.Fatalf("[teefd] save credentials: %v", err)
	}
	fmt.Printf("Paired device %q (id=%s) with %s\n", cfg.DeviceName, cfg.DeviceID, cfg.HubURL)
	fmt.Printf("Detected CLIs: %s\n", strings.Join(clis, ", "))
	fmt.Printf("Credentials saved with 0600 permissions to %s\n", *cfgPath)

	if !*noStart {
		pidFile, logFile := daemonProcPaths(*cfgPath)
		if _, running := proc.IsRunning(pidFile); running {
			_, _ = proc.Stop(pidFile)
		}
		childArgs := []string{"start", "--foreground", "--config", *cfgPath}
		pid, err := proc.SpawnDetached(pidFile, logFile, childArgs)
		if err != nil {
			log.Printf("[teefd] paired successfully, but failed to auto-start daemon: %v (run `teefd start`)", err)
			return
		}
		fmt.Printf("teefd daemon started automatically (pid=%d, logs=%s)\n", pid, logFile)
	}
}

func cmdShare(args []string) {
	fs := flag.NewFlagSet("share", flag.ContinueOnError)
	label := fs.String("label", "", "Display folder label")
	stack := fs.String("stack", "Workspace Files", "Folder contents summary")
	cfgPath := fs.String("config", daemon.DefaultConfigPath(), "Device config file path")
	if !parseFlags(fs, args, "Usage: teefd share <path> [flags]\n\nShare a local directory with the paired Teef Hub.") {
		return
	}

	if fs.NArg() < 1 {
		log.Fatal("[teefd] usage: teefd share <path> [--label <name>]")
	}
	abs, err := filepath.Abs(fs.Arg(0))
	if err != nil {
		log.Fatalf("[teefd] invalid path: %v", err)
	}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		abs = resolved
	}
	info, err := os.Stat(abs)
	if err != nil || !info.IsDir() {
		log.Fatalf("[teefd] directory does not exist: %s", abs)
	}

	cfg, err := daemon.LoadConfig(*cfgPath)
	if err != nil {
		log.Fatalf("[teefd] load config: %v", err)
	}
	for _, existing := range cfg.SharedDirs {
		if existing.Path == abs {
			fmt.Printf("Already sharing %s\n", abs)
			return
		}
	}
	repoName := *label
	if repoName == "" {
		repoName = filepath.Base(abs)
	}
	cfg.SharedDirs = append(cfg.SharedDirs, domain.DeviceDirectory{
		ID:       "dir-" + uuid.NewString()[:8],
		Path:     abs,
		RepoName: repoName,
		Branch:   "local",
		Stack:    *stack,
	})
	if err := daemon.SaveConfig(*cfgPath, cfg); err != nil {
		log.Fatalf("[teefd] save config: %v", err)
	}
	notifyRunningDaemon(*cfgPath)
	fmt.Printf("Shared folder %s (%s).\n", abs, repoName)
}

func cmdUnshare(args []string) {
	fs := flag.NewFlagSet("unshare", flag.ContinueOnError)
	cfgPath := fs.String("config", daemon.DefaultConfigPath(), "Device config file path")
	if !parseFlags(fs, args, "Usage: teefd unshare <path> [flags]\n\nRemove a shared local directory from this device.") {
		return
	}

	if fs.NArg() < 1 {
		log.Fatal("[teefd] usage: teefd unshare <path>")
	}
	abs, _ := filepath.Abs(fs.Arg(0))
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		abs = resolved
	}

	cfg, err := daemon.LoadConfig(*cfgPath)
	if err != nil {
		log.Fatalf("[teefd] load config: %v", err)
	}
	next := make([]domain.DeviceDirectory, 0, len(cfg.SharedDirs))
	removed := false
	for _, d := range cfg.SharedDirs {
		if d.Path == abs || d.Path == fs.Arg(0) {
			removed = true
			continue
		}
		next = append(next, d)
	}
	if !removed {
		fmt.Printf("Folder not currently shared: %s\n", abs)
		return
	}
	cfg.SharedDirs = next
	if err := daemon.SaveConfig(*cfgPath, cfg); err != nil {
		log.Fatalf("[teefd] save config: %v", err)
	}
	notifyRunningDaemon(*cfgPath)
	fmt.Printf("Unshared folder %s\n", abs)
}

func cmdStart(args []string) {
	fs := flag.NewFlagSet("start", flag.ContinueOnError)
	cfgPath := fs.String("config", daemon.DefaultConfigPath(), "Device config file path")
	foreground := fs.Bool("foreground", false, "Run in foreground instead of detached background mode")
	if !parseFlags(fs, args, "Usage: teefd start [flags]\n\nStart the teefd device daemon (detached by default).") {
		return
	}

	cfg, err := daemon.LoadConfig(*cfgPath)
	if err != nil {
		log.Fatalf("[teefd] load config: %v", err)
	}
	if cfg.DeviceToken == "" || cfg.HubURL == "" {
		log.Fatalf("[teefd] device not paired yet — run `teefd pair --hub <url> --token <code>` first")
	}

	pidFile, logFile := daemonProcPaths(*cfgPath)
	if !*foreground {
		childArgs := append([]string{"start", "--foreground"}, args...)
		pid, err := proc.SpawnDetached(pidFile, logFile, childArgs)
		if err != nil {
			log.Fatalf("[teefd] failed to start detached: %v", err)
		}
		fmt.Printf("teefd started in detached mode (pid=%d)\n", pid)
		fmt.Printf("  Device: %s (%s)\n", cfg.DeviceName, cfg.DeviceID)
		fmt.Printf("  Hub:    %s\n", cfg.HubURL)
		fmt.Printf("  Logs:   %s\n", logFile)
		fmt.Printf("  Stop:   teefd stop\n")
		return
	}

	_ = proc.WritePID(pidFile)
	defer proc.RemovePID(pidFile)

	adapters := daemon.BuiltinAdapters(daemon.LoadCustomAdapters(""))
	tunnel, err := daemon.NewTunnel(cfg, *cfgPath, adapters)
	if err != nil {
		log.Fatalf("[teefd] init tunnel: %v", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	watchReloadSignal(ctx, tunnel.ReloadConfig)

	log.Printf("[teefd] %s starting for %s (hub=%s, sharedDirs=%d)", version.Summary("teefd"), cfg.DeviceName, cfg.HubURL, len(cfg.SharedDirs))
	if err := tunnel.Run(ctx); err != nil {
		log.Fatalf("[teefd] tunnel stopped with error: %v", err)
	}
}

func cmdStop(args []string) {
	fs := flag.NewFlagSet("stop", flag.ContinueOnError)
	cfgPath := fs.String("config", daemon.DefaultConfigPath(), "Device config file path")
	if !parseFlags(fs, args, "Usage: teefd stop [flags]\n\nStop the detached teefd background daemon.") {
		return
	}

	pidFile, _ := daemonProcPaths(*cfgPath)
	pid, err := proc.Stop(pidFile)
	if err != nil {
		fmt.Printf("teefd is not running (%v)\n", err)
		return
	}
	fmt.Printf("Stopped teefd (pid=%d)\n", pid)
}

func cmdLogs(args []string) {
	fs := flag.NewFlagSet("logs", flag.ContinueOnError)
	cfgPath := fs.String("config", daemon.DefaultConfigPath(), "Device config file path")
	lines := fs.Int("n", 80, "Number of lines to show")
	if !parseFlags(fs, args, "Usage: teefd logs [flags]\n\nShow recent log lines from the detached teefd daemon.") {
		return
	}

	_, logFile := daemonProcPaths(*cfgPath)
	out, err := proc.TailLogs(logFile, *lines)
	if err != nil {
		log.Fatalf("[teefd] read logs %s: %v", logFile, err)
	}
	fmt.Println(out)
}

func cmdStatus(args []string) {
	fs := flag.NewFlagSet("status", flag.ContinueOnError)
	cfgPath := fs.String("config", daemon.DefaultConfigPath(), "Device config file path")
	if !parseFlags(fs, args, "Usage: teefd status [flags]\n\nShow teefd daemon status, pairing info, detected CLIs, and shared folders.") {
		return
	}

	cfg, err := daemon.LoadConfig(*cfgPath)
	if err != nil {
		log.Fatalf("[teefd] load config: %v", err)
	}
	adapters := daemon.BuiltinAdapters(daemon.LoadCustomAdapters(""))
	clis := daemon.DetectInstalledCLIs(adapters)
	pidFile, logFile := daemonProcPaths(*cfgPath)

	fmt.Println(version.Summary("teefd"))
	if pid, running := proc.IsRunning(pidFile); running {
		fmt.Printf("Daemon: running (pid=%d, logs=%s)\n", pid, logFile)
	} else {
		fmt.Println("Daemon: stopped")
	}
	fmt.Printf("Device: %s (%s · %s)\n", cfg.DeviceName, cfg.OS, cfg.Hostname)
	fmt.Printf("Hub:    %s (paired=%v, id=%s)\n", cfg.HubURL, cfg.DeviceToken != "", cfg.DeviceID)
	fmt.Printf("CLIs:   %s\n", strings.Join(clis, ", "))
	fmt.Printf("Shared Folders (%d):\n", len(cfg.SharedDirs))
	for _, d := range cfg.SharedDirs {
		fmt.Printf("  - %s (%s)\n", d.Path, d.RepoName)
	}
	fmt.Printf("Browser: %s\n", browserSummary(browser.NewInstaller(daemon.BrowserDataDir(*cfgPath))))
}

func cmdBrowser(args []string) {
	sub := "status"
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		sub, args = args[0], args[1:]
	}
	fs := flag.NewFlagSet("browser", flag.ContinueOnError)
	cfgPath := fs.String("config", daemon.DefaultConfigPath(), "Device config file path")
	if !parseFlags(fs, args, "Usage: teefd browser [status|install] [flags]\n\n"+
		"status   Show whether Chromium is downloaded, a download in progress, and open browser sessions (default)\n"+
		"install  Download Chromium now instead of on the first browser task") {
		return
	}
	dataDir := daemon.BrowserDataDir(*cfgPath)
	inst := browser.NewInstaller(dataDir)
	switch sub {
	case "status":
		pidFile, _ := daemonProcPaths(*cfgPath)
		_, running := proc.IsRunning(pidFile)
		printBrowserStatus(inst, dataDir, running)
	case "install":
		downloaded := false
		inst.Logf = func(format string, a ...any) {
			downloaded = true
			fmt.Printf(format+"\n", a...)
		}
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		bin, err := inst.Ensure(ctx)
		if err != nil {
			log.Fatalf("[teefd] browser install: %v", err)
		}
		switch info, ok := inst.Installed(); {
		case downloaded:
		case ok && inst.ExecPath == "":
			fmt.Printf("Chromium %s is already installed: %s\n", info.Version, info.Binary)
		default:
			fmt.Printf("Chromium is ready: %s\n", bin)
		}
	default:
		fmt.Fprintf(os.Stderr, "unknown browser command: %s (use status or install)\n", sub)
		os.Exit(2)
	}
}

// browserSummary is the one-line Chromium state shown by `teefd status` and `teefd browser`.
func browserSummary(inst *browser.Installer) string {
	if inst.ExecPath != "" {
		return "using TEEF_CHROMIUM_PATH (" + inst.ExecPath + ")"
	}
	if info, ok := inst.Installed(); ok {
		return fmt.Sprintf("Chromium %s ready (downloaded %s)", info.Version, info.InstalledAt.Local().Format("2006-01-02 15:04"))
	}
	if mb, ok := chromiumDownloadInProgress(inst.Dir); ok {
		return fmt.Sprintf("downloading Chromium now (%d MB so far)", mb)
	}
	return "Chromium not downloaded yet; it downloads on the first browser task, or run `teefd browser install`"
}

// chromiumDownloadInProgress reports the size of a partial Chromium download, if any.
func chromiumDownloadInProgress(dir string) (int64, bool) {
	matches, _ := filepath.Glob(filepath.Join(dir, "download-*.zip"))
	var newest os.FileInfo
	for _, m := range matches {
		if fi, err := os.Stat(m); err == nil && (newest == nil || fi.ModTime().After(newest.ModTime())) {
			newest = fi
		}
	}
	// A file untouched for minutes is left over from an interrupted download.
	if newest == nil || time.Since(newest.ModTime()) > 2*time.Minute {
		return 0, false
	}
	return newest.Size() >> 20, true
}

func printBrowserStatus(inst *browser.Installer, dataDir string, daemonRunning bool) {
	if strings.EqualFold(strings.TrimSpace(os.Getenv("TEEF_BROWSER")), "off") {
		fmt.Println("Note:     TEEF_BROWSER=off is set in this shell; a daemon started with it runs without the browser")
	}
	fmt.Println("Browser:  " + browserSummary(inst))
	if info, ok := inst.Installed(); ok && inst.ExecPath == "" {
		fmt.Println("Binary:   " + info.Binary)
	}
	if !daemonRunning {
		fmt.Println("Sessions: none (daemon stopped)")
		return
	}
	sessions, err := browser.ReadSessions(dataDir)
	if err != nil {
		fmt.Printf("Sessions: unreadable (%v)\n", err)
		return
	}
	if len(sessions) == 0 {
		fmt.Println("Sessions: none open (a pod's browser starts on its first browser action)")
		return
	}
	fmt.Printf("Sessions (%d):\n", len(sessions))
	for _, s := range sessions {
		where := s.URL
		if s.Title != "" {
			where = s.Title + " (" + s.URL + ")"
		}
		fmt.Printf("  - pod %s: %s", s.PodID, browserStateLabel(s))
		if where != "" {
			fmt.Printf(" · %s", where)
		}
		fmt.Println()
	}
}

func browserStateLabel(s browser.SessionInfo) string {
	switch s.State {
	case "starting":
		return "starting (downloading or launching Chromium)"
	case "agent":
		return "agent in control"
	case "awaiting_operator":
		return "needs you: " + s.Reason
	case "operator":
		return "you are in control"
	case "error":
		return "error: " + s.Error
	}
	return s.State
}

func cmdUpdate(args []string) {
	fs := flag.NewFlagSet("update", flag.ContinueOnError)
	ver := fs.String("version", "", "Target version tag to install (optional, defaults to latest)")
	repo := fs.String("repo", "", "GitHub repository owner/name (default ayyshim/teef)")
	check := fs.Bool("check", false, "Check for updates without replacing binary")
	if !parseFlags(fs, args, "Usage: teefd update [flags]\n\nSelf-update the teefd binary from GitHub Releases (verified via SHA-256 checksums).") {
		return
	}

	res, err := updater.Run(context.Background(), updater.Options{
		BinaryName: "teefd",
		Version:    *ver,
		Repo:       *repo,
		CheckOnly:  *check,
	})
	if err != nil {
		log.Fatalf("[teefd] update failed: %v", err)
	}
	if *check {
		fmt.Printf("Current: %s · Latest: %s (%s)\n", res.CurrentVersion, res.TargetVersion, res.AssetName)
		return
	}
	if !res.Updated {
		fmt.Printf("teefd is already at %s\n", res.CurrentVersion)
		return
	}
	fmt.Printf("Updated teefd: %s -> %s (%s)\n", res.CurrentVersion, res.TargetVersion, res.TargetPath)
	fmt.Println("Restart running daemon with `teefd stop && teefd start` to activate the new version.")
}
