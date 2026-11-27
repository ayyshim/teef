# System Design & Engineering Requirements — Reef (Distributed Spatial Multi-Agent Hub)

> **Instructions for Antigravity IDE**:
> Build **Reef**, a production-grade, distributed spatial multi-agent orchestration platform inspired by `github.com/subagentic/coral` and Miro.
> Implement the full monorepo using **Go (Hub Backend)**, **Go (Cross-Platform Client Device Daemon)**, and **Next.js (App Router + TypeScript + Tailwind CSS v4 Frontend)**.
> Follow every architectural boundary, UX rule, data schema, protocol contract, and security requirement below strictly.

---

## 1. Product Vision & Non-Negotiable Core Principles

Reef is a **Hub-and-Spoke Spatial Multi-Agent Workspace** built for **all disciplines**—law students drafting appellate briefs, indie filmmakers running pre-production, academic researchers, writers, product teams, and software engineers.

### Core Invariants
1. **Strict Orchestrator Authority (No Manual Task Wiring)**:
   - The human Operator **never** manually connects tasks, draws dependency wires, or edits DAG edges.
   - The Operator interacts strictly through the **Orchestrator** (chat control plane) to create goals, spawn tasks, steer agents mid-flight, disband goals/tasks mid-flight, close/archive goals, switch teams, add/modify members, adjust CLI/effort levels, mount/unmount folders, approve gates, and organize layout.
   - Direct canvas manipulation by the Operator is strictly limited to spatial navigation (`Select`, `Hand Pan`), repositioning cards/frames, and spatial annotations (`Sticky Note`, `Operator Frame`, `Shared Team Memory`).
2. **Hub-and-Spoke Multi-Device Execution**:
   - One Operator can pair **multiple client devices** (macOS laptop, Linux workstation, Windows editing rig, cloud VM).
   - Each client device runs a lightweight **Go Client Daemon (`reef-agent`)** that reports installed agentic CLIs (`claude`, `antigravity`, `gemini`, `codex`, `opencode`, custom CLI runners) and exposes Operator-approved local directories.
   - The Operator mounts specific directories from any connected device into a Reef Workspace. The Hub Orchestrator dispatches different team members' pods to different devices and directories simultaneously, harnessing heterogeneous agents across machines inside one unified canvas.
3. **Member-Centric Team Composition + Shared Library**:
   - Teams are composed of custom **Team Members** (each member can hold any custom role in any discipline).
   - Each member explicitly attaches:
     - A **Persona** from the shared **Library** (optional custom instruction overrides).
     - One or more **Skills** from the shared **Library** (reusable checklists, triggers, allowed tools).
     - A **CLI Agent Runtime** (`Claude Code`, `Antigravity CLI`, `Gemini CLI`, `Codex CLI`, `OpenCode`, `QA Runner`).
     - A **Reasoning Effort Level** (`low | medium | high | max`).
     - An **Autonomy Policy** (`ask_always | ask_risky | auto_safe`) and optional preferred Client Device.
   - The **Library** ships with rich multi-discipline preset Personas & Skills (Legal, Film & Media, Research, Writing, Engineering, Design, Security, Operations) and allows creating/editing/deleting custom entries.
4. **Omnipotent Workspace Orchestrator**:
   - Through natural conversation, the Orchestrator can inspect or control **everything** in the workspace: goals, tasks, team switching, adding/configuring members, mounting folders, resolving approvals, spatial framing, tidying, closing/archiving goals, and disbanding goals or individual tasks mid-flight.
   - **Threaded Non-Mutating Q&A**: If the Operator asks an informational question that does not alter active work (e.g., *"What is Clara waiting on?"*, *"What rules are in Shared Memory?"*, *"Summarize the current outputs?"*), or replies inside an existing thread, the Orchestrator MUST answer **threaded directly to that message (`parent_message_id`)** without mutating or interrupting any active agent pods.
5. **Clean Canvas Lifecycle (Close vs. Disband)**:
   - **Close & Archive Goal**: Snapshots the goal, spawned/downstream tasks, produced outputs, edges, **Orchestrator-created spatial frames**, activities, and messages into immutable history (`archived_goals`), removing them from the live canvas so the board stays clean while preserving Operator-created frames and Shared Team Memory. Archived goals can be browsed in full and **Reopened onto the canvas**.
   - **Disband Mid-Flight (Goal or Task)**: Upon Operator chat request (e.g., *"disband this goal"*, *"cancel Elena's task"*), the Hub immediately signals the target Go Client Daemon(s) to terminate active CLI process groups, clears pending gates, removes the pod(s)/goal/drafts and any emptied Orchestrator spatial frames from the canvas, and records a `Disband` event.

---

## 2. Target Monorepo Architecture

```text
reef/
├── apps/
│   ├── hub-server/                  # Go 1.23+ Central Hub Backend
│   │   ├── cmd/reef-hub/main.go
│   │   ├── internal/
│   │   │   ├── api/                 # REST HTTP handlers (chi / net/http) + OpenAPI schemas
│   │   │   ├── ws/                  # Dual WebSocket hubs: Browser UI fanout + Device Daemon tunnel
│   │   │   ├── orchestrator/        # Intent classifier (Inquiry vs. Mutation), DAG planner,
│   │   │   │                        # Mid-flight steerer, Disbander, Goal Archiver,
│   │   │   │                        # Context-Aware Specialist & Action Suggestion Engine
│   │   │   ├── scheduler/           # Cross-device pod dispatcher, dependency unblocker, gate broker
│   │   │   ├── artifacts/           # Diff computation, clean vs. redline renderer, review threads
│   │   │   ├── store/               # PostgreSQL repository (pgxpool + sqlc) & migrations
│   │   │   ├── auth/                # User auth (JWT/session) + Device pairing tokens
│   │   │   └── domain/              # Core typed domain structs & event models
│   │   ├── migrations/              # SQL migrations (goose / golang-migrate)
│   │   └── go.mod
│   │
│   ├── device-agent/                # Go 1.23+ Cross-Platform Client Device Daemon
│   │   ├── cmd/reef-agent/main.go   # CLI: `reef-agent pair`, `reef-agent share <dir>`, `reef-agent start`
│   │   ├── internal/
│   │   │   ├── tunnel/              # Persistent auto-reconnecting WebSocket/gRPC client to Hub
│   │   │   ├── discovery/           # Auto-detects installed CLIs (claude, antigravity, gemini, codex, opencode)
│   │   │   ├── sandbox/             # Strictly allowlisted mounted directories & path-traversal guard
│   │   │   ├── runner/              # Isolated PTY/process-group executor with effort/persona/skill injection
│   │   │   │                        # Streaming stdout/stderr parser, gate interceptor, SIGTERM->SIGKILL disband
│   │   │   ├── watcher/             # fsnotify file-change & git/unified-diff capture for produced outputs
│   │   │   └── config/              # Local encrypted device credentials & shared folder registry (~/.reef/)
│   │   └── go.mod
│   │
│   └── web/                         # Next.js 15 (App Router) + React 19 + TypeScript + Tailwind CSS v4
│       ├── src/
│       │   ├── app/                 # App Router pages, layout (Instrument Sans, Inter, IBM Plex Mono)
│       │   ├── components/
│       │   │   ├── canvas/          # Infinite CanvasViewport, Spatial Flow Heatmap SVG, Bezier Wire Layer,
│       │   │   │                    # MinimapControls (with Spatial Flow Legend stacked on top), ToolRail
│       │   │   ├── nodes/           # GoalNodeView, AgentNodeView, DiffNodeView, FrameNodeView,
│       │   │   │                    # MemoryNodeView, StickyNodeView
│       │   │   ├── drawer/          # WorkspaceDrawer (Orchestrator Chat w/ threads & filters +
│       │   │   │                    # Context-Aware Suggestions, Needs You Inbox, Live Feed)
│       │   │   ├── explorer/        # Unified 5-tab Workspace Explorer (Goals, Outputs, Tasks, Timeline, Messages)
│       │   │   ├── studio/          # Hub Studio (Teams & Members w/ Suggested Specialists, Library, Devices & Folders)
│       │   │   └── modals/          # AgentInspectorModal (live PTY/CLI stream), DiffModal (line-by-line review)
│       │   ├── hooks/               # WebSocket live sync store (Zustand), Undo/Redo, Optimistic drag sync
│       │   └── lib/                 # Typed API client, schema types, JSON export/import
│       └── package.json
│
├── packages/
│   └── protocol/                    # Shared JSON Schema / Protobuf contracts for Hub <-> Daemon <-> Web
└── docker-compose.yml               # PostgreSQL 16 + Hub Server + Next.js Web
```

---

## 3. System Architecture Diagram

```text
┌────────────────────────────────────────────────────────────────────────────────────────┐
│                            Next.js 15 Spatial Hub Frontend                             │
│  • Infinite Canvas (CSS translate3d + SVG Bezier Wires + Spatial Flow Heatmap ON)      │
│  • Bottom-Right Minimap with Spatial Flow Legend & Hotspots stacked directly on top    │
│  • Right Drawer: Orchestrator Chat (Threaded Q&A, Goal/Thread/Indie Filters,           │
│    Context-Aware Suggestions) | Needs You Inbox | Live Activity Feed                   │
│  • Unified 5-Tab Explorer: Goals (Active/Closed) · Outputs · Tasks · Timeline · Chat   │
│  • Hub Studio: Teams & Members · Personas & Skills Library · Paired Devices & Folders  │
└───────────────────────────────────────▲────────────────────────────────────────────────┘
                                        │ REST (HTTPS) + Real-Time WebSocket (Events/PTY)
┌───────────────────────────────────────▼────────────────────────────────────────────────┐
│                              Go Hub Backend (`reef-hub`)                               │
│  ┌─────────────────────┐  ┌──────────────────────────┐  ┌───────────────────────────┐  │
│  │ Orchestrator Engine │  │ DAG Scheduler & Gate Hub │  │ Artifact & Redline Engine │  │
│  │ • Inquiry vs Mutate │  │ • Dependency Unblocker   │  │ • Clean vs Tracked Diff   │  │
│  │ • Goal Decomposer   │  │ • Needs You Queue        │  │ • Line Comments & Reviews │  │
│  │ • Mid-Flight Steer  │  │ • Device/CLI Router      │  │ • Snapshot Archiver       │  │
│  │ • Disband & Archive │  │ • Context Suggestions    │  │ • Download / Export       │  │
│  └──────────┬──────────┘  └─────────────┬────────────┘  └─────────────┬─────────────┘  │
│             └───────────────────────────┼─────────────────────────────┘                │
│                                         ▼                                              │
│                  PostgreSQL 16 (Workspaces, DAG, Threads, Archives, Library)           │
└───────────────────▲─────────────────────────────────────────────▲──────────────────────┘
                    │ Authenticated WSS Tunnel                    │ Authenticated WSS Tunnel
┌───────────────────▼────────────────────┐      ┌─────────────────▼──────────────────────┐
│ Go Client Daemon (`reef-agent`) — Mac  │      │ Go Client Daemon (`reef-agent`) — Rig  │
│ • CLIs: claude, gemini, antigravity    │      │ • CLIs: codex, opencode, gemini        │
│ • Shared Dirs: ~/law-school/briefs     │      │ • Shared Dirs: ~/films/short-film      │
│ • PTY Runner + fsnotify Diff Capture   │      │ • PTY Runner + fsnotify Diff Capture   │
│ • Process-Group Kill on Disband        │      │ • Process-Group Kill on Disband        │
└────────────────────────────────────────┘      └────────────────────────────────────────┘
```

---

## 4. Go Hub Backend (`apps/hub-server`) Specification

### 4.1 Core Responsibilities
- **Workspace & Spatial Graph Persistence**: Stores boards, nodes (`frame`, `goal`, `agent`, `diff`, `memory`, `sticky`), Orchestrator-managed `edges`, `viewport`, `mounted_directories`, `inbox_items`, `activities`, `chat_messages`, and `archived_goals`.
- **Orchestrator Control Plane**:
  - **Intent Classification (`Inquiry` vs. `Mutation`)**:
    - Non-mutating informational requests (or explicit replies to an existing `parent_message_id` thread) execute read-only inspection over live & archived state and persist a threaded reply (`parent_message_id`, `category = 'inquiry'`, `intent_tag = 'Inquiry'`) **without modifying any active pod, edge, or gate**.
    - Mutating intents dispatch structured workspace operations:
      1. `CreateGoal`: Decomposes goal into wired Agent Pods + Orchestrator `Workstream` Frame (`created_by = 'orchestrator'`) + initial edges + device dispatch commands.
      2. `AddTask`: Spawns a single pod for a chosen/matched team member, wires dependencies, and dispatches to the best mounted device/folder.
      3. `SteerMidFlight`: Pins the operator directive into `Shared Team Memory`, transitions affected pods to `revising`, pushes live steering instructions down the device daemon tunnel to running CLI sessions.
      4. `DisbandGoal` / `DisbandTask`: Sends immediate `CANCEL_EXECUTION` frames to connected Go Client Daemons, removes the disbanded pod(s)/goal/outputs/edges/open gates, removes emptied Orchestrator-created spatial frames (`created_by != 'operator'`), and logs a `Disband` activity.
      5. `CloseGoal`: Collects the goal, spawned/downstream tasks, outputs, edges, **all Orchestrator-created spatial frames tied to that goal** (`created_by != 'operator'`), related activities, and goal messages into `archived_goals`, deletes them from live board tables, and broadcasts `GOAL_ARCHIVED` to clients.
      6. `ReopenGoal`: Restores an archived goal snapshot (including its `frames[]`, tasks, outputs, and edges) back onto the live canvas.
      7. `WorkspaceAdmin`: Switch active team, add custom team member (auto-matching Library persona & skills), update member CLI runtime / effort level, mount/unmount device directory, bulk-approve pending gates/outputs, create spatial frame/sticky, or run `AutoTidy`.
- **Context-Aware Suggestion Engine (`GET /api/workspaces/:id/suggestions`)**:
  - Evaluates active goals, mounted directory metadata (repo/folder names, file extensions, discipline stack), open `Needs You` bottlenecks, running/revising pods, pending outputs, and current team roster against the user's Persona & Skill Library.
  - Returns:
    - `agent_suggestions[]`: Top Library Personas not yet on the active team with match score, human-readable `reason`, recommended `cli_runtime`, `effort_level`, `skill_ids`, and ready-to-execute `chat_command`.
    - `action_suggestions[]`: Timely Orchestrator actions (`inquiry`, `unblock`, `steer`, `disband`, `close`).
- **Unified Gate Broker ("Needs You")**:
  - Receives `GATE_REQUESTED` events (`permission`, `question`, `diff_review`) from Go Client Daemons or internal workflow checks.
  - Transitions the owning Agent Pod to `needs_you`, pushes an alert to the browser WebSocket, and suspends the remote daemon execution until the Operator resolves it (`approve`, `deny`, or `answer` with optional `pin_to_memory: true`).
  - On resolution, relays `GATE_RESOLVED` back to the Go Client Daemon and automatically evaluates downstream `queued` pods whose incoming dependency edges are now satisfied.

### 4.2 PostgreSQL Schema (Core Tables)

```sql
-- Users & Authentication
CREATE TABLE users (
  id UUID PRIMARY KEY,
  email TEXT UNIQUE NOT NULL,
  display_name TEXT NOT NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Paired Client Devices & Shared Directories
CREATE TABLE client_devices (
  id UUID PRIMARY KEY,
  user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  name TEXT NOT NULL,
  hostname TEXT NOT NULL,
  os TEXT NOT NULL CHECK (os IN ('macOS', 'Linux', 'Windows')),
  status TEXT NOT NULL DEFAULT 'offline' CHECK (status IN ('online', 'busy', 'offline')),
  location TEXT NOT NULL DEFAULT '',
  installed_clis JSONB NOT NULL DEFAULT '[]',
  token_hash TEXT NOT NULL,
  last_seen_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE device_directories (
  id UUID PRIMARY KEY,
  device_id UUID NOT NULL REFERENCES client_devices(id) ON DELETE CASCADE,
  abs_path TEXT NOT NULL,
  repo_name TEXT NOT NULL,
  branch_label TEXT NOT NULL DEFAULT 'main',
  stack_summary TEXT NOT NULL DEFAULT '',
  UNIQUE (device_id, abs_path)
);

-- Shared Library: Personas & Skills
CREATE TABLE library_skills (
  id UUID PRIMARY KEY,
  user_id UUID REFERENCES users(id) ON DELETE CASCADE, -- NULL = global preset
  name TEXT NOT NULL,
  category TEXT NOT NULL,
  description TEXT NOT NULL,
  triggers JSONB NOT NULL DEFAULT '[]',
  checklist_steps JSONB NOT NULL DEFAULT '[]',
  allowed_tools JSONB NOT NULL DEFAULT '[]',
  enabled BOOLEAN NOT NULL DEFAULT TRUE,
  is_preset BOOLEAN NOT NULL DEFAULT FALSE
);

CREATE TABLE library_personas (
  id UUID PRIMARY KEY,
  user_id UUID REFERENCES users(id) ON DELETE CASCADE, -- NULL = global preset
  name TEXT NOT NULL,
  domain TEXT NOT NULL,
  archetype TEXT NOT NULL,
  tone TEXT NOT NULL,
  instructions TEXT NOT NULL,
  recommended_skill_ids JSONB NOT NULL DEFAULT '[]',
  default_effort TEXT NOT NULL CHECK (default_effort IN ('low', 'medium', 'high', 'max')),
  is_preset BOOLEAN NOT NULL DEFAULT FALSE
);

-- Teams & Custom Members
CREATE TABLE teams (
  id UUID PRIMARY KEY,
  user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  name TEXT NOT NULL,
  domain TEXT NOT NULL,
  mission TEXT NOT NULL,
  autonomy_policy TEXT NOT NULL CHECK (autonomy_policy IN ('strict_gates', 'balanced', 'autonomous_diff')),
  collaboration_mode TEXT NOT NULL CHECK (collaboration_mode IN ('parallel', 'sequential')),
  guardrails JSONB NOT NULL DEFAULT '[]',
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE team_members (
  id UUID PRIMARY KEY,
  team_id UUID NOT NULL REFERENCES teams(id) ON DELETE CASCADE,
  name TEXT NOT NULL,
  role TEXT NOT NULL,
  monogram TEXT NOT NULL,
  accent_hex TEXT NOT NULL,
  persona_id UUID REFERENCES library_personas(id) ON DELETE SET NULL,
  custom_instructions TEXT,
  skill_ids JSONB NOT NULL DEFAULT '[]',
  cli_runtime TEXT NOT NULL,
  effort_level TEXT NOT NULL CHECK (effort_level IN ('low', 'medium', 'high', 'max')),
  autonomy TEXT NOT NULL CHECK (autonomy IN ('ask_always', 'ask_risky', 'auto_safe')),
  preferred_device_id UUID REFERENCES client_devices(id) ON DELETE SET NULL,
  sort_order INT NOT NULL DEFAULT 0
);

-- Workspaces (Boards), Spatial Nodes, Orchestrator Edges
CREATE TABLE workspaces (
  id UUID PRIMARY KEY,
  user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  name TEXT NOT NULL,
  subtitle TEXT NOT NULL DEFAULT '',
  active_team_id UUID REFERENCES teams(id) ON DELETE SET NULL,
  viewport JSONB NOT NULL DEFAULT '{"x":0,"y":0,"zoom":0.85}',
  simulation_running BOOLEAN NOT NULL DEFAULT TRUE,
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE workspace_mounts (
  workspace_id UUID NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
  device_id UUID NOT NULL REFERENCES client_devices(id) ON DELETE CASCADE,
  directory_id UUID NOT NULL REFERENCES device_directories(id) ON DELETE CASCADE,
  PRIMARY KEY (workspace_id, device_id, directory_id)
);

CREATE TABLE canvas_nodes (
  id UUID PRIMARY KEY,
  workspace_id UUID NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
  node_type TEXT NOT NULL CHECK (node_type IN ('frame', 'goal', 'agent', 'diff', 'memory', 'sticky')),
  created_by TEXT NOT NULL DEFAULT 'orchestrator' CHECK (created_by IN ('orchestrator', 'operator')),
  x DOUBLE PRECISION NOT NULL,
  y DOUBLE PRECISION NOT NULL,
  width DOUBLE PRECISION NOT NULL,
  height DOUBLE PRECISION NOT NULL,
  z_index INT NOT NULL DEFAULT 10,
  payload JSONB NOT NULL -- Discriminated node attributes (steps, logs, terminalLines, diff lines, comments, etc.)
);

CREATE TABLE canvas_edges (
  id UUID PRIMARY KEY,
  workspace_id UUID NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
  source_id UUID NOT NULL REFERENCES canvas_nodes(id) ON DELETE CASCADE,
  target_id UUID NOT NULL REFERENCES canvas_nodes(id) ON DELETE CASCADE,
  kind TEXT NOT NULL CHECK (kind IN ('dependency', 'produces', 'context')),
  label TEXT
);

-- Unified Needs You Inbox, Threaded Chat Messages, Activity Stream, Closed Goal Archives
CREATE TABLE inbox_items (
  id UUID PRIMARY KEY,
  workspace_id UUID NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
  node_id UUID NOT NULL,
  agent_name TEXT NOT NULL,
  kind TEXT NOT NULL CHECK (kind IN ('permission', 'question', 'diff_review')),
  title TEXT NOT NULL,
  detail TEXT NOT NULL,
  command_preview TEXT,
  options JSONB,
  status TEXT NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'resolved')),
  resolution TEXT,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE chat_messages (
  id UUID PRIMARY KEY,
  workspace_id UUID NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
  sender TEXT NOT NULL CHECK (sender IN ('operator', 'orchestrator')),
  body TEXT NOT NULL,
  category TEXT NOT NULL CHECK (category IN ('goal', 'inquiry', 'workspace', 'standalone')),
  goal_id UUID,
  goal_title TEXT,
  parent_message_id UUID REFERENCES chat_messages(id) ON DELETE CASCADE,
  intent_tag TEXT,
  actions JSONB NOT NULL DEFAULT '[]',
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE activity_events (
  id UUID PRIMARY KEY,
  workspace_id UUID NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
  actor TEXT NOT NULL,
  action TEXT NOT NULL,
  detail TEXT NOT NULL,
  node_id UUID,
  kind TEXT NOT NULL CHECK (kind IN ('handoff', 'gate', 'memory', 'diff', 'system', 'steer')),
  started_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  duration_ms INT DEFAULT 0
);

CREATE TABLE archived_goals (
  id UUID PRIMARY KEY,
  workspace_id UUID NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
  goal_id UUID NOT NULL,
  team_name TEXT NOT NULL,
  summary_note TEXT NOT NULL,
  snapshot JSONB NOT NULL, -- Full snapshot: goal, tasks[], outputs[], edges[], frames[], activities[], messages[]
  closed_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
```

### 4.3 REST & WebSocket API Contracts

- **Workspaces & Spatial State**:
  - `GET /api/workspaces` | `POST /api/workspaces` | `GET /api/workspaces/:id` | `DELETE /api/workspaces/:id`
  - `PATCH /api/workspaces/:id/nodes/batch` (debounced position/resize updates for drag & frame move)
  - `POST /api/workspaces/:id/operator-nodes` (strictly limited to `sticky`, `frame` with `created_by=operator`, `memory`)
  - `POST /api/workspaces/:id/tidy` | `GET /api/workspaces/:id/export` | `POST /api/workspaces/import`
- **Orchestrator & Goal Lifecycle**:
  - `POST /api/workspaces/:id/orchestrator/messages` (`{ text, reply_to_message_id?, goal_id? }`)
  - `GET /api/workspaces/:id/suggestions` (returns `agent_suggestions` & `action_suggestions`)
  - `POST /api/workspaces/:id/goals/:goalId/close`
  - `POST /api/workspaces/:id/goals/:goalId/disband`
  - `POST /api/workspaces/:id/tasks/:agentId/disband`
  - `POST /api/workspaces/:id/archives/:archiveId/reopen`
- **Inbox Gates & Output Reviews**:
  - `POST /api/workspaces/:id/inbox/:itemId/resolve` (`{ action: 'approve'|'deny'|'answer', resolution, pin_to_memory }`)
  - `POST /api/workspaces/:id/diffs/:diffId/approve`
  - `POST /api/workspaces/:id/diffs/:diffId/request-changes` (`{ note }`)
  - `POST /api/workspaces/:id/diffs/:diffId/comments` (`{ text, line_number? }`)
  - `GET /api/workspaces/:id/diffs/:diffId/download`
- **Hub Studio (Teams, Library, Devices)**:
  - `GET/POST/PUT/DELETE /api/teams` + `POST /api/workspaces/:id/active-team`
  - `GET/POST/PUT/DELETE /api/library/personas` & `/api/library/skills`
  - `POST /api/devices/pair-token` (generates short-lived pairing code for `reef-agent pair`)
  - `GET /api/devices` | `DELETE /api/devices/:id` | `POST /api/workspaces/:id/mounts/toggle`
- **Real-Time Browser WebSocket (`/ws/workspaces/:id`)**:
  - Pushes granular deltas: `NODE_UPSERT`, `NODE_DELETE`, `EDGE_SYNC`, `TERMINAL_LINE`, `GATE_OPENED`, `GATE_RESOLVED`, `CHAT_MESSAGE`, `ACTIVITY_APPEND`, `DEVICE_STATUS`, `GOAL_ARCHIVED`, `GOAL_DISBANDED`, `HEATMAP_TICK`.

---

## 5. Go Client Device Daemon (`apps/device-agent`) Specification

A single statically-linked Go binary (`reef-agent`) running natively on **macOS, Linux, and Windows**.

### 5.1 CLI Commands
- `reef-agent pair --hub https://hub.example.com --token <one-time-code>`: Exchanges pairing token for a long-lived device credential stored in `~/.reef/device.json` (`0600` permissions).
- `reef-agent share <path> [--label <name>]`: Adds an absolute local folder to the device's explicit allowlist so it can be mounted in the Reef Hub UI.
- `reef-agent unshare <path>`: Revokes Hub access to a directory and cancels any running pods inside it.
- `reef-agent start`: Starts the daemon, probes installed CLIs, opens the outbound WSS tunnel (`/ws/device`), and listens for Orchestrator execution jobs.

### 5.2 CLI Discovery & Adapter Layer
On startup and periodically (every 60s), `discovery` checks `PATH` and known install locations for:
- `claude` (`Claude Code`)
- `antigravity` (`Antigravity CLI`)
- `gemini` (`Gemini CLI`)
- `codex` (`Codex CLI`)
- `opencode` (`OpenCode`)
- Custom configured CLI adapters in `~/.reef/adapters.yaml`

Each adapter implements a common Go interface:
```go
type CLIAdapter interface {
    Name() string
    Detect() (version string, installed bool)
    BuildCommand(ctx context.Context, job DispatchJob) (*exec.Cmd, error)
    ParseStreamLine(line string) (StreamEvent, bool) // Detects logs, step completions, permission prompts, questions
}
```

### 5.3 Isolated Execution, Diff Capture & Mid-Flight Cancellation
- **Path Sandboxing (`internal/sandbox`)**: Before spawning any job or reading/writing files, canonicalize paths via `filepath.EvalSymlinks` and reject any path outside the Operator's explicitly shared directories.
- **Prompt & Context Assembly**: Injects the team member's attached **Library Persona instructions**, **Skill checklists & allowed tools**, **Effort Level flag** (`--effort low|medium|high|max`), and current **Shared Team Memory** entries into the CLI session context.
- **Live Streaming & Gate Interception**:
  - Uses `creack/pty` (Unix) / ConPTY (Windows) to stream real-time terminal lines (`cmd`, `info`, `patch`, `warn`, `ok`) to the Hub over WebSocket.
  - When a CLI requests shell permission or asks a clarifying question (or autonomy policy is `ask_always`/`ask_risky`), the daemon pauses stdin, sends `GATE_REQUESTED` to the Hub, and waits for `GATE_RESOLVED` before writing approval/guidance back to the PTY.
- **File Diff & Artifact Capture (`internal/watcher`)**:
  - Watches the mounted directory (`fsnotify`) during job execution, computes unified diffs against pre-job snapshots (works for both Git repos and non-Git folders such as Law briefs, Markdown notes, and Fountain film scripts), and emits `DIFF_PRODUCED` events to the Hub.
- **Mid-Flight Steering & Disband**:
  - On `STEER_POD`: injects the updated Orchestrator directive directly into the active session (or restarts the step with appended steering context).
  - On `CANCEL_EXECUTION` (mid-flight task or goal disband): immediately sends `SIGTERM` to the entire process group (`syscall.Kill(-pgid, syscall.SIGTERM)` on Unix / Job Object terminate on Windows), waits 3s, escalates to `SIGKILL`, stops file watchers, and acknowledges `JOB_DISBANDED` to the Hub.

---

## 6. Next.js 15 Frontend (`apps/web`) Specification

### 6.1 Visual Design System & Typography
- **Font Pairing (`next/font/google` wired into Tailwind v4 `@theme`)**:
  - **Display & Headings**: `Instrument Sans` (`--font-display`, SemiBold 600 / Bold 700, `-0.018em` tracking).
  - **UI & Body**: `Inter` (`--font-sans`, `font-feature-settings: "cv02", "cv03", "cv04", "cv11"`).
  - **Code, Paths, Line Numbers & Metrics**: `IBM Plex Mono` (`--font-mono`, `font-variant-numeric: tabular-nums`).
- **Dual Studio Theme (`@custom-variant dark`)**:
  - Light Studio: `#F7F6F3` warm dot-grid canvas, `#FFFFFF` cards, `#E5E2D9` 1px borders, `#14171F` primary ink, `#5B6270` secondary ink.
  - Dark Studio: `#0F1218` deep-slate dot-grid canvas, `#171B24` cards, `#283040` 1px borders, `#F1F4F9` primary ink, `#94A0B8` secondary ink.
  - Coral primary accent (`#E05A47`) + semantic states: Cobalt `#2563EB` (Running), Orange `#F97316` (Revising), Crimson `#EF4444` (Bottleneck / Gate Blocked), Amber `#D97706` (Pending Approval), Emerald `#16A34A` (Verified / Done).
- **UI Restraint**: Zero static pill enclosures around metadata (use quiet unboxed text with `·` separators), single-line `whitespace-nowrap shrink-0` header controls, single-elevation cards (no nested card shadows).

### 6.2 Layout & Interactive Surfaces
1. **Top Navigation Bar (`h-14`)**:
   - *Left*: `Reef` wordmark + Workspace Switcher dropdown (presets, blank workspace creation).
   - *Center*: `Teams`, `Library`, `Devices (online·mounted)`, `Outputs (count)`, `Timeline`, `History (archived count)`, `Run/Pause`, `Tidy`, `Export`, `Import`.
   - *Right*: Light/Dark Theme toggle, `Needs You (count)`, primary `Orchestrator` CTA.
2. **Left Operator Tool Rail**:
   - `Select (V)`, `Hand Pan (H)`, `Sticky Note (N)`, `Operator Frame (F)`, `Shared Memory (M)`, `Ask Orchestrator (O)`, `Undo`, `Redo`. Zero manual wire/task-creation tools.
3. **Infinite Spatial Canvas (`CanvasViewport`)**:
   - Hardware-accelerated CSS `translate3d + scale` world layer hosting sharp React DOM cards (`GoalNodeView` with `Close` & `Steer`, `AgentNodeView`, `DiffNodeView`, `FrameNodeView`, `MemoryNodeView`, `StickyNodeView`).
   - Floating **Hub Context Strip** (top-left): Active Team + member monograms, Mounted Folders & online device count, and **Spatial Flow Heatmap** toggle.
   - **Spatial Flow Heatmap (Default ON)**: World-space SVG radial thermal halos behind cards + glowing heat flow ribbons on active edges highlighting bottlenecks, high-churn revisions, active compute, and completed work.
   - **Read-Only Orchestrator SVG Bezier Wires**: Animated flow dashes during active execution; hover tooltip explicitly indicates `Orchestrator dependency`.
4. **Bottom-Right Minimap & Spatial Flow Stack (`MinimapControls`)**:
   - **Spatial Flow Heatmap Legend & Live Hotspot Readout** stacked cleanly **directly on top of the Minimap** (`w-[238px]`), displaying the 4 thermal states (`Bottleneck`, `Revising`, `Active Flow`, `Verified`), top live hotspot items with 1-click camera `Focus`, and a hide toggle.
   - Interactive miniature map with drag-to-pan viewport indicator.
   - Compact zoom toolbar (`Heatmap toggle`, `Snap-to-Grid`, `-`, `Zoom %`, `+`, `Fit View`, `Shortcuts`).
5. **Right Collapsible Workspace Drawer (`WorkspaceDrawer`)**:
   - **Orchestrator Tab**:
     - Message Filter Bar: `All` | `Threads` | `Indie` + Goal selector dropdown (active & closed goals).
     - Transcript grouped by `parent_message_id`: top-level messages with collapsible nested reply threads + inline **`Reply in thread`** mini-composer on every top-level message.
     - **Context-Aware Suggestions Panel** directly above the composer: recommended Library specialist card with rationale & 1-click **`Add`** + dynamic state-aware action chips (unblock gate, bump effort, disband task/goal, close goal, threaded inquiry).
   - **Inbox Tab ("Needs You")**: `Waiting` / `Resolved` queues for permissions, questions (with `Pin answer to Shared Team Memory`), and output reviews with 1-click camera focus.
   - **Feed Tab**: Searchable real-time activity feed + quick Shared Memory rule broadcast bar.
6. **Unified 5-Tab Workspace Explorer & History (`FilesExplorerModal`)**:
   - **`Goals`**: Active goals (`Focus`, `Close & Archive`) & Closed/Archived goals (preserved tasks, clickable outputs, message count, `Reopen on Canvas`).
   - **`Outputs`**: Organized across `All | Live Canvas | Closed Goals`, grouped by `Folder | Member | Status`, featuring `Clean Output` vs. `Tracked Redline` preview, Review Notes, Download, Request Changes, and Approve.
   - **`Tasks`**: Complete searchable/filterable directory of active & closed pods with member, role, CLI, effort, device/folder, step progress, runtime, `Focus`, and `Session` actions.
   - **`Timeline`**: Top summary metrics + horizontal **Agent Execution Swimlanes (Gantt)** color-coded by phase + kind-filterable **Chronological Activity Stream**.
   - **`Messages`**: Searchable threaded archive filterable by Goal, Threaded Q&A, and Standalone messages.
7. **Hub Studio (`StudioModal`)**:
   - **Teams & Members**: Full team CRUD, member editor (role, Library Persona, Library Skills, CLI Runtime, Effort Level, Autonomy, Preferred Device) + **Suggested Specialists** 1-click strip matched to the team's discipline.
   - **Library**: Preset & custom Personas and Skills with domain filters and full CRUD.
   - **Devices & Folders**: Pairing wizard (`reef-agent pair` command & live pairing code), online/busy/offline indicators, installed CLI inventory, and 1-click folder mounting/unmounting per workspace.

---

## 7. Security, Reliability & Observability Requirements

- **Strict Directory Sandboxing**: `reef-agent` must never access paths outside explicitly shared directories; symlink escapes must be blocked at OS path resolution time.
- **Process Isolation & Clean Cancellation**: Every dispatched CLI job runs in its own OS process group / Job Object so mid-flight `disband` reliably terminates all child processes without orphaned daemons.
- **Auth & Transport**: TLS/WSS everywhere; device daemons authenticate with revocable per-device tokens hashed at rest in PostgreSQL (`SHA-256` / `argon2id`).
- **Offline Tolerance**: If a client device disconnects mid-task, the Hub marks its active pods `paused` with a clear `Device offline` gate in `Needs You`, and automatically resumes or re-routes once the device reconnects.
- **Deterministic Dev/Demo Mode**: Include a `--sim` flag on `reef-hub` so developers can run the full Go backend + Next.js frontend with simulated virtual devices before pairing real machines.

---

## 8. Phased Implementation Plan for Antigravity IDE

1. **Phase 1 — Monorepo & Shared Contracts**: Initialize `apps/hub-server` (Go), `apps/device-agent` (Go), `apps/web` (Next.js 15 + Tailwind v4), `packages/protocol`, and `docker-compose.yml` (PostgreSQL 16). Apply initial SQL migrations and seed multi-discipline Library Presets (Legal, Film, Research, Engineering).
2. **Phase 2 — Go Hub Backend Core**: Implement REST endpoints, WebSocket broker (browser + device channels), Orchestrator intent router (threaded non-mutating Q&A, goal decomposition, mid-flight steer, mid-flight disband, goal close/archive with Orchestrator frame cleanup, reopen), DAG scheduler, Gate broker, and `computeContextAwareSuggestions`.
3. **Phase 3 — Go Client Device Daemon (`reef-agent`)**: Implement `pair`, `share`, `unshare`, `start`, CLI auto-discovery, sandboxed path validator, PTY session runner with persona/skill/effort injection, `fsnotify` diff capture, gate pausing, and process-group kill on mid-flight disband.
4. **Phase 4 — Next.js 15 Spatial Hub Frontend**: Build the infinite canvas with Spatial Flow Heatmap (on by default), Minimap with Spatial Flow Legend stacked on top, all 6 node views, Orchestrator Drawer (threads, filters, context-aware suggestions), Needs You Inbox, 5-tab Workspace Explorer & Agent Activity Timeline, Hub Studio, and Light/Dark theme switcher wired to live WebSockets.
5. **Phase 5 — End-to-End Verification**: Test multi-device pairing (2 concurrent `reef-agent` instances), cross-device goal decomposition, threaded non-mutating Q&A, gate approval unblocking, mid-flight task/goal disband verifying OS process termination, and goal close/reopen verifying Orchestrator frame cleanup & restoration.
