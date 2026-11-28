# Backend API Contract — Canvas Polish, Mentions, Attachments & Approvals

This document covers the new and updated backend endpoints, models, and WebSocket events for the frontend team.

---

## 1. Workspace-Scoped Teams

Every `AgentTeam` carries `allowedWorkspaceIds: string[]`, the workspaces it is available in. An **empty list means a global team**, visible in every workspace. The legacy single-owner `workspaceId` is no longer part of the model: on load, a team with a legacy `workspaceId` and no list is migrated to `allowedWorkspaceIds: [workspaceId]` (teams without one stay global) and the field is dropped. Whenever a workspace is given, only teams allowed in it plus global teams are returned; all teams are never returned.

- `GET /api/workspaces/{id}/teams` — Lists teams allowed in `{id}` plus global teams (`404` if workspace missing).
- `GET /api/workspaces/{id}/teams/{teamId}` — Returns a single team (`404` if missing or not allowed in `{id}`).
- `POST /api/workspaces/{id}/teams` — Creates a team. `allowedWorkspaceIds` omitted defaults to `[{id}]`; `[]` creates a global team. Every entry must be an existing workspace (`400` `allowed workspace "<id>" not found` otherwise; `404` if `{id}` is missing or the body names an existing team not allowed in `{id}`).
- `PUT /api/workspaces/{id}/teams/{teamId}` — Updates a team allowed in `{id}` (`404` otherwise). `allowedWorkspaceIds` omitted keeps the stored list; a provided list (including `[]`) replaces it, with the same validation. A board whose active team is no longer allowed in it has its `activeTeamId` cleared.
- `DELETE /api/workspaces/{id}/teams/{teamId}` — Deletes a team allowed in `{id}` (`404` otherwise). The team is removed for every workspace and cleared as the active team of any board using it.
- `POST /api/workspaces/{id}/active-team` — `{ "teamId": "..." }` (`404` if the team is not allowed in `{id}`; the board is left unchanged).
- Legacy unscoped routes (`/api/teams...`) take the workspace from `?workspaceId=` (`400` if unknown) and default to the default workspace on create; a body `workspaceId` is ignored.
- Deleting a workspace removes it from every team's list. A team that was restricted to only that workspace is deleted instead of becoming global.
- Creating a workspace with `starterTeamId` still clones that team into the new workspace (`allowedWorkspaceIds: [newId]`). Importing a workspace bundle scopes its teams to the imported workspace.
- `GET /api/state?workspaceId={id}` — Returns a snapshot scoped to workspace `{id}` (defaults to the default workspace when omitted; `404` if unknown). `teams` contains only teams allowed in `{id}` plus global teams. `personas` and `skills` contain the global library (entries without a `workspaceId`) plus entries owned by `{id}`. `boards` holds the full board for `{id}` and a summary (no nodes, chat, inbox or attachments) for every other workspace.
- Persona and skill lists (`/api/workspaces/{id}/personas|skills`) follow the same rule: global library plus entries owned by `{id}`.
- Persona objects can carry `defaultCliRuntime` and `defaultModel`. This applies to `GET /api/state`, `GET /api/library/personas` and `GET /api/workspaces/{id}/personas[/{personaId}]`, and to `POST`/`PUT` on both route families.
  - Both fields are optional and omitted when empty.
  - A save replaces the whole persona, so a body without them clears them.
  - When a member is added from chat or by the AI orchestrator, a matched persona supplies its recommended skills, and any CLI, model or effort the request left empty. The model applies only when the final CLI equals `defaultCliRuntime`.
- `domain` and `category` accept `Content & Marketing`.
- `GET /api/workspaces/{id}/suggestions`: `agentSuggestions[].cliRuntime` can come from the persona default.
- On boot, the hub adds preset personas and skills from newer releases once, tracked by `presetVersion` in the persisted state. It never overwrites edits or re-adds deleted presets.
- `POST /api/workspaces/{id}/reset-presets` — Clears workspace `{id}` (canvas, chat, inbox, attachments, and personas/skills it owns) while keeping its name, logo and teams. Other workspaces are untouched. The UI's "Reset workspace" uses this route outside sim mode. `POST /api/reset-presets` still resets the whole hub.

### WebSocket isolation
- Browser sockets subscribe to one workspace room; events (`SNAPSHOT`, `CHAT_MESSAGE`, `NODE_*`, ...) are delivered only to the room matching the event's `workspaceId`.
- Global events such as `DEVICE_STATUS` are fanned out per room with a snapshot scoped to that room's workspace (`Hub.BroadcastScoped`), never a full cross-workspace snapshot.
- Device frames (`JOB_*`, `TERMINAL_LINE`, `STEP_PROGRESS`, `GATE_REQUESTED`, `DIFF_PRODUCED`) must carry `workspaceId` and `nodeId`; frames whose node does not exist on that workspace's board are dropped.

---

## 2. Stable Entity Short IDs & Operator Mentions

Every workspace (`Board`), goal, task (`agent`), planned task, note (`sticky`, `memory`, `MemoryEntry`), output (`diff`), `Attachment`, approval (`InboxItem`), chat message (`ChatMessage`), team, persona and skill receives a stable 4-char lowercase base36 `shortId` (e.g. `"k7m2"`), preserved across reloads.

### Model additions
- `CanvasNode.shortId?: string`
- `MemoryEntry.shortId?: string`
- `Attachment.shortId?: string` (matches its canvas node `type: "attachment"` `shortId`)
- `Board.shortId?`, `InboxItem.shortId?`, `ChatMessage.shortId?`, `PlannedTask.shortId?`, `AgentTeam.shortId?`, `PersonaProfile.shortId?`, `Skill.shortId?`

Short IDs are derived deterministically from the entity ID, unique within their workspace, and backfilled for existing data on load and after every mutation. Existing short IDs are never changed.

### Orchestrator Chat Mention Syntax
Supported tokens in `POST /api/workspaces/{id}/orchestrator/messages`:
- `@t:<shortId>` — Task / agent pod (injects owner, status, steps, modified files, result summary/logs)
- `@n:<shortId>` — Sticky note, memory card, or individual memory entry
- `@o:<shortId>` — Output / diff card (injects clean file content + open review comments)
- `@a:<shortId>` — Attachment (injects extracted text where available, or file path + metadata)
- `@g:<shortId>` — Goal (injects prompt, plan, and close-review summary)
- `@i:<shortId>` — Approval / inbox item (injects title, detail, command preview, status, resolution)

Lookup is case-insensitive and also accepts full entity IDs as fallback.

### Workspace scoping of mentions
Mentions are resolved only against the board of the workspace in the request path (`{id}`), including its archived goals. A short or full ID belonging to another workspace is reported as `[Not found on this workspace]` and no foreign content is injected. Attachments stamped with a different `workspaceId` are skipped even if they appear on the board.

---

## 3. Attachments (Orchestrator Chat, Agent Chat & Canvas)

### Endpoints
- `POST /api/workspaces/{id}/attachments` → `201 Created`
  - Accepts `multipart/form-data` (up to 25 MiB):
    - `file` (required) — image, PDF, text/code, or arbitrary binary
    - `goalId` (optional) — links to a goal
    - `podId` (optional) — links to a pod (auto-infers `goalId` from the pod's parent goal; if pod is active, immediately delivers context mid-flight)
    - `source` (optional) — `"orchestrator_chat" | "agent_chat" | "canvas"`
    - `messageId` (optional)
  - Also accepts `application/json`: `{ fileName, mimeType?, contentBase64? | contentText?, goalId?, podId?, source?, messageId? }`.
  - Response: `{ attachment, node, board }`
- `GET /api/workspaces/{id}/attachments?goalId=...&podId=...` → `200 OK` (`Attachment[]`)
- `GET /api/workspaces/{id}/attachments/{attachmentId}` → `200 OK` (`Attachment`; accepts `id` or `shortId`)
- `GET /api/workspaces/{id}/attachments/{attachmentId}/content` → streams raw bytes (`inline` by default; `?download=1` forces `attachment` disposition)
- `DELETE /api/workspaces/{id}/attachments/{attachmentId}` → `200 OK` `{ deleted, board }` (broadcasts `NODE_DELETE`)

### Linking Attachments via Chat
- **Orchestrator chat**: `POST /api/workspaces/{id}/orchestrator/messages` accepts optional `attachmentIds: string[]`.
  - Sent at goal start (before a goal exists): once the message creates a goal, those attachments (and their canvas nodes + context edges) automatically link to the new goal.
  - Sent mid-flight: links to the active/specified `goalId` and injects full attachment context into the Orchestrator prompt.
- **Agent chat**: `POST /api/workspaces/{id}/tasks/{agentId}/messages`
  - Body: `{ text?: string, attachmentIds?: string[] }`
  - Links attachments to `{agentId}` (and its parent goal), logs the message on the pod, steers the running/resumable pod with attachment content/paths, broadcasts `NODE_UPSERT`, and returns `{ pod, attachments, board }`.

### Shapes & WebSocket Events
- `Board.attachments: Attachment[]`
- `ChatMessage.attachmentIds?: string[]`
- Canvas node: `type: "attachment"` with `attachmentId`, `shortId`, `title` (filename), `mimeType`, `sizeBytes`, `downloadUrl`, `goalId`, `podId`, `text` (excerpt if text-extracted), `filePath`.
- Broadcast events on upload:
  - `ATTACHMENT_ADDED` (the "attachment created" event; sent only to the workspace's own WebSocket room): `{ workspaceId, goalId, podId, attachment, node, board }`. `goalId` / `podId` are empty strings when not linked. The envelope also carries `workspaceId`.
  - `NODE_UPSERT`: `Board`

### Detection, extraction & delivery
- MIME type: content sniffing wins for images and PDFs (a declared `text/plain` PNG is stored as `image/png`); otherwise the declared type, then extension, then sniffing.
- Text extraction (`attachment.extractedText`): UTF-8 text/code files; PDFs via a built-in scanner with `pdftotext` as a fallback when installed. Missing tooling degrades to no text; the file path is still delivered. Images and other binaries are passed to the CLI as absolute `storagePath`.
- Dispatch: every pod prompt lists the attachments linked to the pod or its parent goal (`@a:<shortId>`, path, extracted text).
- Mid-flight steering: uploading with `podId` steers that pod if it is `running`/`revising`/`stuck`; uploading with only `goalId` steers all active pods of that goal; sending `attachmentIds` in an orchestrator message with `goal_id` links them to that goal and steers its active pods for attachments not already linked to it. Without `goal_id` the hub does not pre-link them; the orchestrator's decision links them (e.g. to the goal it creates). The steering message holds the file reference and extracted text.
- Download (`/content`): always sent with `X-Content-Type-Options: nosniff` and `Content-Security-Policy: sandbox`; only PDFs, plain text/markdown and png/jpeg/gif/webp render `inline`, everything else (e.g. HTML, SVG) is forced to `attachment`.

### Team scoping
`GET /api/state`, `GET /api/workspaces/{id}/teams` and the browser WebSocket (initial snapshot and `SNAPSHOT` broadcasts) contain only teams allowed in the workspace of the request or room (its `allowedWorkspaceIds` contains it) plus global teams (empty `allowedWorkspaceIds`). Covered by `team_allowed_workspaces_test.go`, `team_scope*_test.go` and `workspace_isolation_qa_test.go`.

---

## 4. Goal Plan Approval & Close-Review Gating

### Goal Status Lifecycle
`plan` → `orchestrating` → `close_review` → *(archived)*

### Plan Approval
When the Orchestrator creates a goal, it persists `goal.status = "plan"` with `goal.plan` and opens an inbox item (`kind: "plan_approval"`). **Zero pods are started** until the Operator approves.

```json
{
  "plan": {
    "estimatedSeconds": 360,
    "approvedAt": "",
    "approvedBy": "",
    "rejectedAt": "",
    "rejectionNote": "",
    "tasks": [
      {
        "id": "plan-task-...",
        "title": "Build API",
        "prompt": "...",
        "ownerMemberId": "mem-...",
        "ownerName": "Ada",
        "ownerRole": "Backend",
        "cliRuntime": "Claude Code",
        "model": "opus",
        "effortLevel": "high",
        "deviceId": "dev-...",
        "deviceName": "ashimmac.local",
        "workingDir": "/repo",
        "steps": ["..."],
        "ownedPaths": ["backend/"],
        "dependsOn": [],
        "estimatedSeconds": 240
      }
    ]
  }
}
```

- `POST /api/workspaces/{id}/goals/{goalId}/approve-plan`
  - Optional body: `{ "tasks": PlannedTask[] }` (overrides planned tasks before launch if edited by Operator).
  - Materializes pods, wires DAG dependencies, dispatches ready pods, broadcasts `NODE_UPSERT`.
  - Returns `200 OK`: `{ board, goal, spawnedPods }` (`409 Conflict` if not in `plan` state).
- `POST /api/workspaces/{id}/goals/{goalId}/reject-plan`
  - Body: `{ "note"?: string, "discard"?: boolean }`
  - Holds plan with feedback (or removes it when `discard: true`). Returns `200 OK`: `{ board }`.

### Close Review Gating
When all pods of an `orchestrating` goal finish, the backend transitions `goal.status` to `"close_review"`, generates a Markdown **"What Was Done"** summary doc (`summary/<slug>-what-was-done.md`) as a canvas output (`diff`) node, sets `goal.closeReview`, and opens an inbox item (`kind: "close_review"`).

```json
{
  "closeReview": {
    "status": "pending_approval",
    "summaryDocId": "diff-...",
    "filePath": "summary/my-goal-what-was-done.md",
    "summary": "# What Was Done: ...",
    "generatedAt": "2026-11-28T08:00:00Z",
    "approvedAt": "",
    "rejectionNote": ""
  }
}
```

- `POST /api/workspaces/{id}/goals/{goalId}/approve-close`
  - Marks `closeReview.status = "approved"`, archives the goal with the summary doc preserved in `ArchivedGoal.summaryNote`, broadcasts `GOAL_ARCHIVED`, returns `200 OK`: `{ board, archived }`.
- `POST /api/workspaces/{id}/goals/{goalId}/request-close-changes`
  - Body: `{ "note": string }`
  - Marks `closeReview.status = "changes_requested"`, re-opens goal to `"orchestrating"`, broadcasts `NODE_UPSERT`, returns `200 OK`: `{ board }`.
- `POST /api/workspaces/{id}/goals/{goalId}/close`
  - Returns `409 Conflict` with `{ error, goalId, closeReview, board }` if close review has not been approved (unless `{ "approved": true }` is explicitly passed).
- Resolving `plan_approval` or `close_review` inbox items via `POST /api/workspaces/{id}/inbox/{itemId}/resolve` (`action: "approve" | "deny"`) triggers the same approval/rejection flows.

---

## 5. Context-Aware Suggestions

`GET /api/workspaces/{id}/suggestions` now derives `actionSuggestions` from:
1. Pending goal `plan` approvals (`actionType: "approve_plan"`)
2. Pending goal `close_review` approvals (`actionType: "approve_close"`)
3. Open inbox gates & decision options (`actionType: "resolve_gate"`)
4. The **latest Orchestrator chat message** (extracted numbered/A-B choices, plan confirmations, error recovery, questions, and artifact/completion follow-ups)

### `ContextActionSuggestion` shape
```json
{
  "id": "act-approve-plan-goal-1",
  "label": "Approve plan: Auth Hardening",
  "prompt": "Approve the plan for @g:k7m2 and start the pods",
  "kind": "approval | decision | followup | inquiry",
  "actionType": "chat | approve_plan | approve_close | resolve_gate",
  "targetId": "goal-1",
  "priority": 100
}
```

---

## 6. Managed Browser (Native Browser for Pods)

Each Claude Code pod gets its own Chromium, run by **teefd** on the pod's device and visible on the canvas. The Operator can take it over whenever the agent asks for help (or at any time) and hand it back.

### On the device (teefd)
- **Chromium:** Chrome for Testing *headless-shell*, downloaded on first use into `~/.teef/browser/chromium` (next to `device.json`) and re-verified by checksum on start. It is never compiled into teefd. `TEEF_CHROMIUM_PATH` points at an existing Chromium instead; `TEEF_BROWSER=off` turns the feature off.
- **Sessions:** one per pod (keyed by the pod's node id), each with a throwaway profile under `~/.teef/browser/profiles/<podId>` that is deleted on close. A session starts on the agent's first browser action, survives steering relaunches of the CLI, restarts after a crash on the next action, and closes when the job ends or after 10 minutes without use (never while the Operator is involved).
- **Agent tools:** teefd serves an MCP server on `127.0.0.1` and passes each Claude Code job `--mcp-config` with a per-job bearer token, which only reaches that pod's browser. Tools (`mcp__teef-browser__*`): `navigate` (http/https only), `click`, `type`, `read` (text or HTML), `screenshot {path?, full_page?}` (with `path`, an absolute `.png` file, the PNG is saved instead of returned), `viewport {width, height}` (e.g. 1440×900), `eval`, `status`, and `request_help {reason, kind}`, which blocks until the Operator hands back (up to 30 minutes), then returns the current page. Other agent tools fail while the Operator has been asked or is in control. Other CLIs run without the browser.
- **Browser first:** pods that get these tools are told, in their Execution Protocol and in the tools' instructions, to use them for all browsing and screenshots even when a brief names Playwright, Puppeteer, Selenium or Chrome; only the project's own automated test suite may use another browser. The orchestrator is told to assign browser work to Claude Code members and never to write "use Playwright" into briefs for it.
- **States:** `starting` → `agent` → `awaiting_operator` (agent asked) → `operator` (Operator in control) → `agent`; also `error` (e.g. Chromium could not start) and `closed`.
- **Checking it:** `teefd browser status` shows whether Chromium is downloaded (version, binary), a download in progress (MB so far) and the open sessions with their state (read from `~/.teef/browser/sessions.json`, which the daemon keeps current). `teefd browser install` downloads Chromium now instead of on the first browser task. `teefd status` includes a one-line Browser summary. The daemon log (`teefd logs`) records `[teefd] browser:` lines for the download start, 25/50/75% progress, ready, and each pod's browser starting or failing.

### Hub endpoints
All return the web session shape below; errors are `{ "error": "..." }`.
- `GET /api/workspaces/{id}/browser` — `{ "sessions": BrowserSession[] }` for the workspace's open sessions.
- `POST /api/workspaces/{id}/browser/{podId}/takeover` — Operator takes control (from `agent_active` or `awaiting_operator`).
- `POST /api/workspaces/{id}/browser/{podId}/handback` — Returns control to the agent and releases its pending `request_help`.
- `POST /api/workspaces/{id}/browser/{podId}/input` — One input event while `operator_active` (`204`): `{ "kind": "mouse", "action": "move"|"down"|"up", "x", "y", "button"? }`, `{ "kind": "scroll", "x", "y", "deltaX", "deltaY" }` or `{ "kind": "key", "action": "down"|"up", "key", "code", "text"?, "shift"?, "ctrl"?, "alt"?, "meta"? }`. Coordinates are viewport pixels.
- Status codes: `404` no session for the pod in that workspace, `503` the device is offline, `409` the device refused (e.g. input while the agent is in control).

### Shapes & WebSocket events
- `BrowserSession`: `{ podId, state: "starting"|"agent_active"|"awaiting_operator"|"operator_active"|"closed"|"error", url, title?, reason?, error?, viewportWidth, viewportHeight, updatedAt? }`.
- `BROWSER_SESSION` — payload `BrowserSession`, sent to the workspace room on every state or page change.
- `BROWSER_FRAME` — payload `{ podId, data (base64 JPEG), mime, width, height }`, the live view (at most ~10 frames/s, only when the page repaints).
- While a session is `awaiting_operator`, its pod's `waitingOn` reads `Browser needs you: <reason>`, and the health check does not mark the quiet pod as stuck.

### Device protocol
teefd → hub: `BROWSER_STATE` (`protocol.BrowserStatus`) and `BROWSER_FRAME`. Hub → teefd: `BROWSER_CONTROL` `{action: "status"|"takeover"|"handback"}` (answered by `BROWSER_CONTROL_RES`) and `BROWSER_INPUT` (CDP-style `protocol.BrowserInput`). The hub translates between these and the web shapes, and only accepts sessions for pods on the workspace's board.

### Tests
Unit tests run by default. Opt-in tests drive real software: `TEEF_BROWSER_E2E=1` runs the driver against a downloaded Chromium (`TEEF_BROWSER_CACHE` sets the cache dir), and adding `TEEF_BROWSER_CLAUDE_E2E=1` runs a real Claude Code session against the tools and the full hub → teefd → Chromium flow (`TestBrowserFullStack`).

## 7. Pod Usage & Session Cost

### Usage reporting
- teefd reads each Claude Code run's result event and sends its usage on `JOB_COMPLETED` and `JOB_FAILED`, as `JobStatusPayload.usage`: `{ runs, turns, costUsd, inputTokens, outputTokens, cacheReadTokens, cacheWriteTokens }` (`domain.PodUsage`). `costUsd` is Claude Code's `total_cost_usd`, an estimate at API rates. It is reported on a subscription too.
- The hub adds every run (first dispatch plus each resume) to the agent node's `usage`, with the same shape. The node keeps the totals.
- The goal's "What Was Done" close review adds one line, `**Agent usage:** $X at API rates · N turns · T tokens over R run(s)`, summed over its pods.
- The pod inspector shows the same totals in one line.

### How teefd runs Claude Code pods
- Flags: `--disable-slash-commands`. Pods follow Teef's skill checklists, so Claude Code's skill listing is not loaded.
- Environment:
  - `FORCE_PROMPT_CACHING_5M=1`: 5-minute cache writes, at 1.25× input instead of 2×.
  - `CLAUDE_CODE_DISABLE_AUTO_MEMORY=1`: the Operator's auto-memory is neither loaded nor written.
  - `CLAUDE_CODE_AUTO_COMPACT_WINDOW=300000`: compact at 300k instead of ~967k on 1M models.
- Resume:
  - A resumed session (`--resume`) gets the same `--append-system-prompt` as its first run, pinned on the device, so the persona and rules stay and the cached transcript is reused.
  - The follow-up prompt lists only the Shared Team Memory entries and attachments the session has not seen.
  - After a teefd restart, the first resume falls back to the full context.
- Opt-in test: `TEEF_CLAUDE_COST_E2E=1` runs a real Haiku pod and a resume of it (`TestClaudePodCostSettings`). It reads the session transcript and checks two things: every cache write uses the 5-minute TTL, and the resume reads the earlier run from cache.
- Re-dispatch: a dispatch for a job that is still running on the device starts no second process. teefd answers with `JOB_STARTED` `{message: "already running on this device; duplicate dispatch ignored"}`. This happens when the hub resumes paused pods after a tunnel reconnect.

## 8. Operator Questions (Inbox)

### How pods ask
- **Claude Code pods:** teefd serves a second MCP server, `teef`, next to `teef-browser`. It has one tool, `ask_operator` `{question, context?, options?}`, which the agent sees as `mcp__teef__ask_operator`.
  - The call sends `GATE_REQUESTED` `{kind: "question", title, detail, options}`, and the hub opens an Inbox question.
  - The call then waits for the answer: `MCP_TOOL_TIMEOUT` is 1 hour, shared with `request_help`. The pod keeps working in the same run once it has the answer.
  - If the wait times out, the question stays open in the Inbox.
- **Other CLIs:** they write a line starting `QUESTION: `, as before. teefd no longer stops reading their output while the question waits.
- **Safety net:** if a run's result contains a line starting `QUESTION:` or `CLARIFICATION NEEDED:` (also bold, quoted or bulleted), the hub does not complete the pod.
  - It opens an Inbox question with the text from that line on, and the pod becomes `needs_you`.
  - The pod's session, summary and usage are kept, and its dependents stay queued.

### Answers
- `GATE_RESOLVED` now carries `question` and `resumeJob`, the pod's current dispatch context.
- teefd hands the answer to the waiting `ask_operator` call, or to a CLI prompt that reads stdin.
- When nothing waits (the run ended on a question or an error, or the call timed out), teefd resumes the pod's session. The follow-up repeats the question, gives the answer, and says to continue.
- A denial resumes nothing. The hub pauses the pod, as before.
- This also makes answering an "Execution error" gate resume the pod; before, it did nothing.
- Opt-in test: `TEEF_CLAUDE_ASK_E2E=1` (`TestClaudePodAsksTheOperator`) runs a real Haiku pod that must ask. It answers the gate with a value that isn't among the offered options, and checks that the pod used it.
