# Teef Wire Protocol

Shared JSON contracts across:
- **Hub Backend** (`apps/hub-server`)
- **Client Device Daemon** (`apps/device-agent`)
- **Next.js Spatial Frontend** (`apps/web`)

## Channels

1. **Browser WebSocket** — `GET /ws/workspaces/{workspaceId}`
   - Server -> Browser events:
     - `SNAPSHOT` (full workspace state on connect/reconnect)
     - `NODE_UPSERT`
     - `NODE_DELETE`
     - `EDGE_SYNC`
     - `TERMINAL_LINE`
     - `GATE_OPENED`
     - `GATE_RESOLVED`
     - `CHAT_MESSAGE`
     - `ACTIVITY_APPEND`
     - `DEVICE_STATUS`
     - `GOAL_ARCHIVED`
     - `GOAL_DISBANDED`
     - `HEATMAP_TICK`
2. **Device Daemon Tunnel** — `GET /ws/device` (header `Authorization: Bearer <device-token>`)
   - Daemon -> Hub frames:
     - `DEVICE_HELLO` (device metadata, installed CLIs, shared directories)
     - `DEVICE_HEARTBEAT` (status, active jobs, refreshed CLI inventory & directories)
     - `JOB_STARTED`
     - `TERMINAL_LINE`
     - `STEP_PROGRESS`
     - `GATE_REQUESTED`
     - `DIFF_PRODUCED`
     - `JOB_COMPLETED`
     - `JOB_FAILED`
     - `JOB_DISBANDED`
   - Hub -> Daemon frames:
     - `DISPATCH_JOB` (pod, member persona/skills/effort, shared memory, working dir, prompt)
     - `STEER_POD` (mid-flight operator directive)
     - `GATE_RESOLVED` (approve/deny/answer decision to resume PTY stdin)
     - `CANCEL_EXECUTION` (immediate process-group termination on mid-flight disband)
     - `PING`
