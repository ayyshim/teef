package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/ayyshim/teef/backend/internal/api"
	"github.com/ayyshim/teef/backend/internal/proc"
	"github.com/ayyshim/teef/backend/internal/scheduler"
	"github.com/ayyshim/teef/backend/internal/sidecar"
	"github.com/ayyshim/teef/backend/internal/store"
	"github.com/ayyshim/teef/backend/internal/updater"
	"github.com/ayyshim/teef/backend/internal/version"
	"github.com/ayyshim/teef/backend/internal/ws"
	"github.com/ayyshim/teef/backend/webdist"
)

func main() {
	if len(os.Args) > 1 && !strings.HasPrefix(os.Args[1], "-") {
		switch os.Args[1] {
		case "start":
			cmdStart(os.Args[2:])
			return
		case "stop":
			cmdStop(os.Args[2:])
			return
		case "status":
			cmdStatus(os.Args[2:])
			return
		case "logs":
			cmdLogs(os.Args[2:])
			return
		case "update":
			cmdUpdate(os.Args[2:])
			return
		case "version":
			fmt.Println(version.Summary("teef"))
			return
		case "help", "-h", "--help":
			usage()
			return
		default:
			fmt.Fprintf(os.Stderr, "unknown command: %s\n\n", os.Args[1])
			usage()
			os.Exit(1)
		}
	}
	// Bare `teef [flags]` starts the hub (detached by default, --foreground to attach)
	cmdStart(os.Args[1:])
}

func usage() {
	fmt.Println(`teef — Spatial Multi-Agent Hub Server

Usage:
  teef start [flags]                       Start Teef Hub (detached by default; --foreground to attach)
  teef stop [--pid-file <path>]            Stop detached Teef Hub
  teef status [--pid-file <path>]          Show Teef Hub daemon status
  teef logs [-n 80] [--log-file <path>]    Show recent Teef Hub logs
  teef update [--version <VERSION>]        Self-update teef binary (latest or pinned version)
  teef version                             Print binary version`)
}

func cmdStart(args []string) {
	home, _ := os.UserHomeDir()
	defaultState := filepath.Join(home, ".teef", "hub-state.json")
	defaultPID, defaultLog := proc.DefaultPaths("teef")

	fs := flag.NewFlagSet("start", flag.ExitOnError)
	addr := fs.String("addr", envOr("TEEF_ADDR", ":8080"), "HTTP listen address")
	publicURL := fs.String("public-url", envOr("TEEF_PUBLIC_URL", "http://localhost:8080"), "Public Hub URL for magic links and device pairing")
	dbURL := fs.String("db", os.Getenv("DATABASE_URL"), "External PostgreSQL connection string (skips auto-managed Postgres sidecar)")
	noSidecar := fs.Bool("no-sidecar", os.Getenv("TEEF_NO_SIDECAR") == "true", "Skip automatic PostgreSQL and Redis sidecar startup")
	stateFile := fs.String("state-file", envOr("TEEF_STATE_FILE", defaultState), "Local JSON fallback state file if Docker/Postgres is unavailable")
	simMode := fs.Bool("sim", os.Getenv("TEEF_SIM") == "true", "Enable virtual simulated devices & live demo simulation loop")
	noAuth := fs.Bool("no-auth", os.Getenv("TEEF_NO_AUTH") == "true", "Disable Magic Link + TOTP authentication")
	webDir := fs.String("web-dir", os.Getenv("TEEF_WEB_DIR"), "Serve frontend from a local directory instead of embedded assets")
	foreground := fs.Bool("foreground", false, "Run in foreground instead of detached background mode")
	pidFile := fs.String("pid-file", defaultPID, "PID file for detached mode")
	logFile := fs.String("log-file", defaultLog, "Log file for detached mode")
	_ = fs.Parse(args)

	if !*foreground {
		childArgs := append([]string{"start", "--foreground"}, args...)
		pid, err := proc.SpawnDetached(*pidFile, *logFile, childArgs)
		if err != nil {
			log.Fatalf("[teef] failed to start detached: %v", err)
		}
		fmt.Printf("Teef Hub started in detached mode (pid=%d)\n", pid)
		fmt.Printf("  URL:  %s (listening on %s)\n", *publicURL, *addr)
		fmt.Printf("  Logs: %s\n", *logFile)
		fmt.Printf("  Stop: teef stop\n")
		return
	}

	_ = proc.WritePID(*pidFile)
	defer proc.RemovePID(*pidFile)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	dsn := *dbURL
	if !*noSidecar {
		cfg := sidecar.DefaultConfig()
		cfg.EnablePostgres = dsn == ""
		cfg.EnableRedis = true
		ep, err := sidecar.NewManager(cfg).Ensure(ctx)
		if err != nil {
			log.Printf("[teef] auto-sidecar unavailable (%v); continuing with local fallback", err)
		} else {
			if dsn == "" && ep.DatabaseURL != "" {
				dsn = ep.DatabaseURL
			}
			if ep.RedisAddr != "" {
				log.Printf("[teef] redis sidecar ready at %s", ep.RedisAddr)
			}
		}
	}

	var persist store.Persistence
	if dsn != "" {
		pg, err := store.NewPostgresPersistence(ctx, dsn)
		if err != nil {
			log.Printf("[teef] postgres connection failed (%v); falling back to local state file %s", err, *stateFile)
			persist = store.NewFilePersistence(*stateFile)
		} else {
			persist = pg
			log.Printf("[teef] connected to PostgreSQL and applied schema migrations")
		}
	} else {
		persist = store.NewFilePersistence(*stateFile)
		log.Printf("[teef] using local state file: %s", *stateFile)
	}

	st, err := store.New(ctx, persist, *simMode)
	if err != nil {
		log.Fatalf("[teef] store init failed: %v", err)
	}
	defer st.Close()

	hub := ws.NewHub()
	sched := scheduler.New(st, hub, *simMode)
	sched.StartSimLoop(ctx)

	webFS, err := webdist.FS()
	if err != nil {
		log.Fatalf("[teef] embedded web assets error: %v", err)
	}

	srv := api.NewServer(api.Config{
		PublicURL:    *publicURL,
		AuthRequired: !*noAuth,
		SimMode:      *simMode,
		WebFS:        webFS,
		WebDir:       *webDir,
	}, st, hub, sched)

	httpServer := &http.Server{
		Addr:              *addr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		log.Printf("[teef] %s listening on %s (public=%s, auth=%v, sim=%v)", version.Summary("Teef Hub"), *addr, *publicURL, !*noAuth, *simMode)
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("[teef] server error: %v", err)
		}
	}()

	<-ctx.Done()
	log.Printf("[teef] shutting down gracefully...")
	shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = httpServer.Shutdown(shutCtx)
}

func cmdStop(args []string) {
	defaultPID, _ := proc.DefaultPaths("teef")
	fs := flag.NewFlagSet("stop", flag.ExitOnError)
	pidFile := fs.String("pid-file", defaultPID, "PID file")
	_ = fs.Parse(args)

	pid, err := proc.Stop(*pidFile)
	if err != nil {
		fmt.Printf("Teef Hub is not running (%v)\n", err)
		return
	}
	fmt.Printf("Stopped Teef Hub (pid=%d)\n", pid)
}

func cmdStatus(args []string) {
	defaultPID, defaultLog := proc.DefaultPaths("teef")
	fs := flag.NewFlagSet("status", flag.ExitOnError)
	pidFile := fs.String("pid-file", defaultPID, "PID file")
	logFile := fs.String("log-file", defaultLog, "Log file")
	_ = fs.Parse(args)

	fmt.Println(version.Summary("teef"))
	if pid, running := proc.IsRunning(*pidFile); running {
		fmt.Printf("Status: running (pid=%d)\n", pid)
		fmt.Printf("Logs:   %s\n", *logFile)
		return
	}
	fmt.Println("Status: stopped")
}

func cmdLogs(args []string) {
	_, defaultLog := proc.DefaultPaths("teef")
	fs := flag.NewFlagSet("logs", flag.ExitOnError)
	logFile := fs.String("log-file", defaultLog, "Log file")
	lines := fs.Int("n", 80, "Number of lines to show")
	_ = fs.Parse(args)

	out, err := proc.TailLogs(*logFile, *lines)
	if err != nil {
		log.Fatalf("[teef] read logs %s: %v", *logFile, err)
	}
	fmt.Println(out)
}

func cmdUpdate(args []string) {
	fs := flag.NewFlagSet("update", flag.ExitOnError)
	ver := fs.String("version", "", "Target version tag to install (optional, defaults to latest)")
	repo := fs.String("repo", "", "GitHub repository owner/name (default ayyshim/teef)")
	check := fs.Bool("check", false, "Check for updates without replacing binary")
	_ = fs.Parse(args)

	res, err := updater.Run(context.Background(), updater.Options{
		BinaryName: "teef",
		Version:    *ver,
		Repo:       *repo,
		CheckOnly:  *check,
	})
	if err != nil {
		log.Fatalf("[teef] update failed: %v", err)
	}
	if *check {
		fmt.Printf("Current: %s · Latest: %s (%s)\n", res.CurrentVersion, res.TargetVersion, res.AssetName)
		return
	}
	if !res.Updated {
		fmt.Printf("teef is already at %s\n", res.CurrentVersion)
		return
	}
	fmt.Printf("Updated teef: %s -> %s (%s)\n", res.CurrentVersion, res.TargetVersion, res.TargetPath)
	fmt.Println("Restart running instance with `teef stop && teef start` to activate the new version.")
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
