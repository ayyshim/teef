-- Teef Hub Server initial PostgreSQL 16 schema

-- Users & Authentication (Magic Link + Optional 2FA TOTP)
CREATE TABLE IF NOT EXISTS users (
  id UUID PRIMARY KEY,
  email TEXT UNIQUE NOT NULL,
  display_name TEXT NOT NULL,
  totp_secret TEXT NOT NULL DEFAULT '',
  totp_enabled BOOLEAN NOT NULL DEFAULT FALSE,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS magic_links (
  token_hash TEXT PRIMARY KEY,
  email TEXT NOT NULL,
  display_name TEXT NOT NULL DEFAULT '',
  expires_at TIMESTAMPTZ NOT NULL,
  consumed_at TIMESTAMPTZ,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS user_sessions (
  token_hash TEXT PRIMARY KEY,
  user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  totp_verified BOOLEAN NOT NULL DEFAULT FALSE,
  expires_at TIMESTAMPTZ NOT NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Paired Client Devices & Shared Directories
CREATE TABLE IF NOT EXISTS client_devices (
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

CREATE TABLE IF NOT EXISTS device_directories (
  id UUID PRIMARY KEY,
  device_id UUID NOT NULL REFERENCES client_devices(id) ON DELETE CASCADE,
  abs_path TEXT NOT NULL,
  repo_name TEXT NOT NULL,
  branch_label TEXT NOT NULL DEFAULT 'main',
  stack_summary TEXT NOT NULL DEFAULT '',
  UNIQUE (device_id, abs_path)
);

-- Shared Library: Personas & Skills
CREATE TABLE IF NOT EXISTS library_skills (
  id UUID PRIMARY KEY,
  user_id UUID REFERENCES users(id) ON DELETE CASCADE,
  name TEXT NOT NULL,
  category TEXT NOT NULL,
  description TEXT NOT NULL,
  triggers JSONB NOT NULL DEFAULT '[]',
  checklist_steps JSONB NOT NULL DEFAULT '[]',
  allowed_tools JSONB NOT NULL DEFAULT '[]',
  enabled BOOLEAN NOT NULL DEFAULT TRUE,
  is_preset BOOLEAN NOT NULL DEFAULT FALSE
);

CREATE TABLE IF NOT EXISTS library_personas (
  id UUID PRIMARY KEY,
  user_id UUID REFERENCES users(id) ON DELETE CASCADE,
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
CREATE TABLE IF NOT EXISTS teams (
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

CREATE TABLE IF NOT EXISTS team_members (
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
CREATE TABLE IF NOT EXISTS workspaces (
  id UUID PRIMARY KEY,
  user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  name TEXT NOT NULL,
  subtitle TEXT NOT NULL DEFAULT '',
  active_team_id UUID REFERENCES teams(id) ON DELETE SET NULL,
  viewport JSONB NOT NULL DEFAULT '{"x":0,"y":0,"zoom":0.85}',
  simulation_running BOOLEAN NOT NULL DEFAULT FALSE,
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

ALTER TABLE teams ADD COLUMN IF NOT EXISTS workspace_id UUID REFERENCES workspaces(id) ON DELETE CASCADE;
CREATE INDEX IF NOT EXISTS idx_teams_workspace ON teams (workspace_id);

CREATE TABLE IF NOT EXISTS workspace_mounts (
  workspace_id UUID NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
  device_id UUID NOT NULL REFERENCES client_devices(id) ON DELETE CASCADE,
  directory_id UUID NOT NULL REFERENCES device_directories(id) ON DELETE CASCADE,
  PRIMARY KEY (workspace_id, device_id, directory_id)
);

CREATE TABLE IF NOT EXISTS canvas_nodes (
  id UUID PRIMARY KEY,
  workspace_id UUID NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
  node_type TEXT NOT NULL CHECK (node_type IN ('frame', 'goal', 'agent', 'diff', 'memory', 'sticky')),
  created_by TEXT NOT NULL DEFAULT 'orchestrator' CHECK (created_by IN ('orchestrator', 'operator')),
  x DOUBLE PRECISION NOT NULL,
  y DOUBLE PRECISION NOT NULL,
  width DOUBLE PRECISION NOT NULL,
  height DOUBLE PRECISION NOT NULL,
  z_index INT NOT NULL DEFAULT 10,
  payload JSONB NOT NULL
);

CREATE TABLE IF NOT EXISTS canvas_edges (
  id UUID PRIMARY KEY,
  workspace_id UUID NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
  source_id UUID NOT NULL REFERENCES canvas_nodes(id) ON DELETE CASCADE,
  target_id UUID NOT NULL REFERENCES canvas_nodes(id) ON DELETE CASCADE,
  kind TEXT NOT NULL CHECK (kind IN ('dependency', 'produces', 'context')),
  label TEXT
);

-- Unified Needs You Inbox, Threaded Chat Messages, Activity Stream, Closed Goal Archives
CREATE TABLE IF NOT EXISTS inbox_items (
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

CREATE TABLE IF NOT EXISTS chat_messages (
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

CREATE TABLE IF NOT EXISTS activity_events (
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

CREATE TABLE IF NOT EXISTS archived_goals (
  id UUID PRIMARY KEY,
  workspace_id UUID NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
  goal_id UUID NOT NULL,
  team_name TEXT NOT NULL,
  summary_note TEXT NOT NULL,
  snapshot JSONB NOT NULL,
  closed_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Pairing tokens for `teefd pair`
CREATE TABLE IF NOT EXISTS device_pairing_tokens (
  code TEXT PRIMARY KEY,
  user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  expires_at TIMESTAMPTZ NOT NULL,
  consumed_at TIMESTAMPTZ
);

-- Hub instance settings (title, email delivery provider, Discord webhooks)
CREATE TABLE IF NOT EXISTS hub_settings (
  id INT PRIMARY KEY DEFAULT 1 CHECK (id = 1),
  initialized BOOLEAN NOT NULL DEFAULT FALSE,
  instance_title TEXT NOT NULL DEFAULT 'Teef',
  public_url TEXT NOT NULL DEFAULT 'http://localhost:8080',
  admin_email TEXT NOT NULL DEFAULT '',
  email_config JSONB NOT NULL DEFAULT '{}',
  discord_config JSONB NOT NULL DEFAULT '{}',
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Full-state JSON snapshot table for fast atomic workspace hydration on Postgres
CREATE TABLE IF NOT EXISTS hub_state_snapshots (
  user_id UUID PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
  state JSONB NOT NULL,
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_magic_links_email ON magic_links (email);
CREATE INDEX IF NOT EXISTS idx_user_sessions_user ON user_sessions (user_id);
CREATE INDEX IF NOT EXISTS idx_canvas_nodes_workspace ON canvas_nodes (workspace_id);
CREATE INDEX IF NOT EXISTS idx_canvas_edges_workspace ON canvas_edges (workspace_id);
CREATE INDEX IF NOT EXISTS idx_inbox_items_workspace_status ON inbox_items (workspace_id, status);
CREATE INDEX IF NOT EXISTS idx_chat_messages_workspace_created ON chat_messages (workspace_id, created_at);
CREATE INDEX IF NOT EXISTS idx_activity_events_workspace_started ON activity_events (workspace_id, started_at DESC);
CREATE INDEX IF NOT EXISTS idx_archived_goals_workspace ON archived_goals (workspace_id, closed_at DESC);
