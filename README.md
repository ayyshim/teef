# Reef (`teef` + `teefd`)

Distributed spatial multi-agent orchestration hub with a single-binary Go Hub (`teef`, embedding the spatial React frontend) and cross-platform Go Client Device Daemon (`teefd`).

## Project Structure

- `backend/` — Single Go module containing:
  - `cmd/teef` — Central Hub binary (REST API, dual WebSocket hubs, Orchestrator, Scheduler, Magic Link + optional 2FA TOTP auth, Docker Postgres/Redis sidecar bootstrap, embedded frontend SPA)
  - `cmd/teefd` — Client Device Daemon binary (`pair`, `share`, `unshare`, `start`, `status`)
  - `internal/` — Domain models, wire protocol, auth/TOTP, store (local file + PostgreSQL), orchestrator, scheduler, diff engine, sidecar manager, and sandboxed daemon runner
  - `migrations/` — Embedded PostgreSQL 16 schema (`0001_init.sql`)
- `frontend/` — Spatial canvas UI (React 19 + TypeScript + Tailwind CSS v4 + Vite)

## Quick Start

### 1. Build everything (embeds frontend into `bin/teef` and builds `bin/teefd`)

```bash
make build
```

### 2. Run the Hub (`teef`)

```bash
# Default: Magic Link (+ optional 2FA TOTP) enabled, local state file + embedded UI at http://localhost:8080
./bin/teef

# Auto-start local PostgreSQL (+ optional Redis) Docker sidecars:
./bin/teef --sidecar --sidecar-redis

# Or connect to an existing PostgreSQL database:
./bin/teef --db "postgres://reef:reef@localhost:5439/reef?sslmode=disable"
```

SMTP environment variables (optional — when unset, single-use Magic Links are logged to stdout and shown in local dev UI):
`TEEF_SMTP_HOST`, `TEEF_SMTP_PORT`, `TEEF_SMTP_USER`, `TEEF_SMTP_PASS`, `TEEF_SMTP_FROM`.

### 3. Pair & start a Client Device (`teefd`)

Generate a pairing code in **Hub Studio → Devices & Folders → Pair New Device**, then run:

```bash
./bin/teefd pair --hub http://localhost:8080 --token REEF-XXXX-XXXX --name "MacBook Pro"
./bin/teefd share ~/my-project --label my-project
./bin/teefd start
```

### 4. Development Mode (Hot Reload UI + Live Go Hub)

```bash
# Terminal 1
make dev-hub

# Terminal 2
make dev-web
```

## Docker Compose

```bash
docker compose up --build
```
