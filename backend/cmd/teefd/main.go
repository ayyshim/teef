package main

import (
	"bytes"
	"context"
	"encoding/json"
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

	"github.com/ayyshim/teef/backend/internal/daemon"
	"github.com/ayyshim/teef/backend/internal/domain"
	"github.com/google/uuid"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(1)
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
	case "status":
		cmdStatus(args)
	default:
		usage()
		os.Exit(1)
	}
}

func usage() {
	fmt.Println(`teefd — Reef Client Device Daemon

Usage:
  teefd pair --hub <url> --token <code> [--name <label>] [--config <path>]
  teefd share <path> [--label <name>] [--stack <summary>] [--config <path>]
  teefd unshare <path> [--config <path>]
  teefd start [--config <path>]
  teefd status [--config <path>]`)
}

func cmdPair(args []string) {
	fs := flag.NewFlagSet("pair", flag.ExitOnError)
	hubURL := fs.String("hub", "http://localhost:8080", "Reef Hub URL")
	token := fs.String("token", "", "One-time pairing code from Hub Studio")
	name := fs.String("name", "", "Friendly device name")
	location := fs.String("location", "Local Machine", "Device location label")
	cfgPath := fs.String("config", daemon.DefaultConfigPath(), "Device config file path")
	_ = fs.Parse(args)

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
}

func cmdShare(args []string) {
	fs := flag.NewFlagSet("share", flag.ExitOnError)
	label := fs.String("label", "", "Display folder label")
	stack := fs.String("stack", "Workspace Files", "Folder contents summary")
	cfgPath := fs.String("config", daemon.DefaultConfigPath(), "Device config file path")
	_ = fs.Parse(args)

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
	fmt.Printf("Shared folder %s (%s). Restart or wait for heartbeat to sync with Hub.\n", abs, repoName)
}

func cmdUnshare(args []string) {
	fs := flag.NewFlagSet("unshare", flag.ExitOnError)
	cfgPath := fs.String("config", daemon.DefaultConfigPath(), "Device config file path")
	_ = fs.Parse(args)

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
	fmt.Printf("Unshared folder %s\n", abs)
}

func cmdStart(args []string) {
	fs := flag.NewFlagSet("start", flag.ExitOnError)
	cfgPath := fs.String("config", daemon.DefaultConfigPath(), "Device config file path")
	_ = fs.Parse(args)

	cfg, err := daemon.LoadConfig(*cfgPath)
	if err != nil {
		log.Fatalf("[teefd] load config: %v", err)
	}
	if cfg.DeviceToken == "" || cfg.HubURL == "" {
		log.Fatalf("[teefd] device not paired yet — run `teefd pair --hub <url> --token <code>` first")
	}

	adapters := daemon.BuiltinAdapters(daemon.LoadCustomAdapters(""))
	tunnel, err := daemon.NewTunnel(cfg, adapters)
	if err != nil {
		log.Fatalf("[teefd] init tunnel: %v", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	log.Printf("[teefd] starting daemon for %s (hub=%s, sharedDirs=%d)", cfg.DeviceName, cfg.HubURL, len(cfg.SharedDirs))
	if err := tunnel.Run(ctx); err != nil {
		log.Fatalf("[teefd] tunnel stopped with error: %v", err)
	}
}

func cmdStatus(args []string) {
	fs := flag.NewFlagSet("status", flag.ExitOnError)
	cfgPath := fs.String("config", daemon.DefaultConfigPath(), "Device config file path")
	_ = fs.Parse(args)

	cfg, err := daemon.LoadConfig(*cfgPath)
	if err != nil {
		log.Fatalf("[teefd] load config: %v", err)
	}
	adapters := daemon.BuiltinAdapters(daemon.LoadCustomAdapters(""))
	clis := daemon.DetectInstalledCLIs(adapters)

	fmt.Printf("Device: %s (%s · %s)\n", cfg.DeviceName, cfg.OS, cfg.Hostname)
	fmt.Printf("Hub:    %s (paired=%v, id=%s)\n", cfg.HubURL, cfg.DeviceToken != "", cfg.DeviceID)
	fmt.Printf("CLIs:   %s\n", strings.Join(clis, ", "))
	fmt.Printf("Shared Folders (%d):\n", len(cfg.SharedDirs))
	for _, d := range cfg.SharedDirs {
		fmt.Printf("  - %s (%s)\n", d.Path, d.RepoName)
	}
}
