package main

import (
	"context"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/ayyshim/teef/backend/internal/api"
	"github.com/ayyshim/teef/backend/internal/scheduler"
	"github.com/ayyshim/teef/backend/internal/sidecar"
	"github.com/ayyshim/teef/backend/internal/store"
	"github.com/ayyshim/teef/backend/internal/ws"
	"github.com/ayyshim/teef/backend/webdist"
)

func main() {
	home, _ := os.UserHomeDir()
	defaultState := filepath.Join(home, ".teef", "hub-state.json")

	addr := flag.String("addr", envOr("TEEF_ADDR", ":8080"), "HTTP listen address")
	publicURL := flag.String("public-url", envOr("TEEF_PUBLIC_URL", "http://localhost:8080"), "Public Hub URL for magic links and device pairing")
	dbURL := flag.String("db", os.Getenv("DATABASE_URL"), "PostgreSQL connection string (optional)")
	enableSidecar := flag.Bool("sidecar", os.Getenv("TEEF_SIDECAR") == "true", "Auto-start local PostgreSQL sidecar via Docker")
	enableRedis := flag.Bool("sidecar-redis", os.Getenv("TEEF_SIDECAR_REDIS") == "true", "Also start local Redis sidecar via Docker")
	stateFile := flag.String("state-file", envOr("TEEF_STATE_FILE", defaultState), "Local JSON state file when PostgreSQL is not configured")
	simMode := flag.Bool("sim", true, "Enable virtual simulated devices & live demo simulation loop")
	noAuth := flag.Bool("no-auth", os.Getenv("TEEF_NO_AUTH") == "true", "Disable Magic Link + TOTP authentication (dev convenience)")
	webDir := flag.String("web-dir", os.Getenv("TEEF_WEB_DIR"), "Serve frontend from a local directory instead of embedded assets")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	dsn := *dbURL
	if dsn == "" && (*enableSidecar || *enableRedis) {
		cfg := sidecar.DefaultConfig()
		cfg.EnablePostgres = *enableSidecar
		cfg.EnableRedis = *enableRedis
		ep, err := sidecar.NewManager(cfg).Ensure(ctx)
		if err != nil {
			log.Printf("[teef] sidecar bootstrap skipped (%v); falling back to local file store", err)
		} else {
			if ep.DatabaseURL != "" {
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
			log.Fatalf("[teef] postgres connection failed: %v", err)
		}
		persist = pg
		log.Printf("[teef] connected to PostgreSQL and applied schema migrations")
	} else {
		persist = store.NewFilePersistence(*stateFile)
		log.Printf("[teef] using local state file: %s (pass --sidecar or --db for PostgreSQL)", *stateFile)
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
		log.Printf("[teef] Teef Hub listening on %s (public=%s, auth=%v, sim=%v)", *addr, *publicURL, !*noAuth, *simMode)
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

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
