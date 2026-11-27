<p align="left">
  <img src="assets/teef-logo.svg" alt="Teef logo" width="72" height="72" />
</p>

# Teef (`teef` + `teefd`)

Distributed spatial multi-agent orchestration hub with a single production Go Hub binary (`teef`, embedding the spatial frontend + auto-managed PostgreSQL & Redis sidecars) and cross-platform Go Client Device Daemon (`teefd`).

## Project Structure

- `backend/` — Single Go module for both binaries:
  - `cmd/teef` — Teef Hub binary (detached daemon, REST + dual WebSocket hubs, Orchestrator, Scheduler, Initial Setup, Magic Link + optional 2FA TOTP, SMTP/AWS SES/Resend/Postmark email delivery, Discord Orchestrator webhooks, auto-managed Postgres & Redis sidecars, self-updater, embedded frontend)
  - `cmd/teefd` — Teef Client Device Daemon (`pair`, `share`, `unshare`, `start`, `stop`, `status`, `logs`, `update`)
  - `internal/` — Domain, protocol, auth/TOTP, notify (email + Discord), store (Postgres + local JSON fallback), orchestrator, scheduler, artifacts, sidecar, proc (detached mode), updater, version, and sandboxed daemon runner
  - `migrations/` — Embedded PostgreSQL 16 schema (`0001_init.sql`)
- `frontend/` — Spatial canvas UI (React 19 + TypeScript + Tailwind CSS v4 + Vite)

## Production Build

```bash
# Build production frontend + stripped binaries (bin/teef and bin/teefd)
make build-prod VERSION=v0.1.0

# Build cross-platform release artifacts + checksums.txt in dist/release/
make release VERSION=v0.1.0
```

## Running Teef Hub (`teef`)

`teef` starts **detached in the background** by default and **automatically starts local PostgreSQL and Redis sidecars** via Docker (or uses `--db` / `DATABASE_URL` when supplied, falling back cleanly to `~/.teef/hub-state.json` if Docker is unavailable).

```bash
./bin/teef start                     # Start detached (auto-starts Postgres + Redis)
./bin/teef status                    # Check PID, version, and log path
./bin/teef logs -n 100               # View Hub logs
./bin/teef stop                      # Stop detached Hub
./bin/teef update                    # Update to latest release
./bin/teef update --version v0.2.0   # Update to a specific version
```

On first open at `http://localhost:8080`, the **Initial Teef Hub Setup** wizard lets you configure:
1. **Instance Title & Public URL** + Operator admin email
2. **Email Delivery Provider** (Local Console, SMTP, AWS SES, Resend, or Postmark) with 1-click test email
3. **Discord Webhooks** for Orchestrator updates & notices (Goals, Needs You Gates, Steering, Disbands, Devices) with 1-click test notice

Optional **2FA TOTP** can be enabled anytime via the shield icon in the top bar (**Hub Settings & Security**).

## Running Client Device Daemon (`teefd`)

Generate a live pairing code in **Hub Studio → Devices & Folders → Pair New Device**:

```bash
./bin/teefd pair --hub http://localhost:8080 --token TEEF-XXXX-XXXX --name "MacBook Pro"
./bin/teefd share ~/my-project --label my-project
./bin/teefd start                    # Runs detached in background
./bin/teefd status                   # Shows PID, CLIs, and shared folders
./bin/teefd logs                     # Shows daemon logs
./bin/teefd stop                     # Stops detached daemon
./bin/teefd update                   # Self-update (supports --version <VERSION>)
```

## Docker Compose

```bash
docker compose up --build
```
