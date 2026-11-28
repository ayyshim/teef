# Backend API Contract — Canvas Polish, Mentions, Attachments & Approvals

This document covers the new and updated backend endpoints, models, and WebSocket events for the frontend team.

---

## 1. Workspace-Scoped Teams

Every `AgentTeam` is strictly owned by one workspace (`workspaceId`).

- `GET /api/workspaces/{id}/teams` — Lists teams owned by workspace `{id}` (`404` if workspace missing).
- `GET /api/workspaces/{id}/teams/{teamId}` — Returns a single team (`404` if missing or owned by another workspace).
- `POST /api/workspaces/{id}/teams` — Creates a team scoped to `{id}` (`404` if referencing a foreign team ID).
- `PUT /api/workspaces/{id}/teams/{teamId}` — Updates a team owned by `{id}` (`404` if foreign).
- `DELETE /api/workspaces/{id}/teams/{teamId}` — Deletes a team owned by `{id}` (`404` if foreign).
- `POST /api/workspaces/{id}/active-team` — `{ "teamId": "..." }` (`404` if team is not owned by `{id}`).
- `GET /api/state?workspaceId={id}` — Optional `workspaceId` filter returns `teams` scoped strictly to `{id}` (`404` if unknown workspace). Without `workspaceId`, returns the full snapshot with every team tagged with its `workspaceId`.

---

## 2. Stable Entity Short IDs & Operator Mentions

Every goal, task (`agent`), note (`sticky`, `memory`, `MemoryEntry`), output (`diff`), and `Attachment` receives a stable 4-char lowercase base36 `shortId` (e.g. `"k7m2"`), preserved across reloads.

### Model additions
- `CanvasNode.shortId?: string`
- `MemoryEntry.shortId?: string`
- `Attachment.shortId?: string` (matches its canvas node `type: "attachment"` `shortId`)

### Orchestrator Chat Mention Syntax
Supported tokens in `POST /api/workspaces/{id}/orchestrator/messages`:
- `@t:<shortId>` — Task / agent pod (injects owner, status, steps, modified files, result summary/logs)
- `@n:<shortId>` — Sticky note, memory card, or individual memory entry
- `@o:<shortId>` — Output / diff card (injects clean file content + open review comments)
- `@a:<shortId>` — Attachment (injects extracted text where available, or file path + metadata)
- `@g:<shortId>` — Goal (injects prompt, plan, and close-review summary)

Lookup is case-insensitive and also accepts full entity IDs as fallback.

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
  - `ATTACHMENT_ADDED`: `{ attachment, node, board }`
  - `NODE_UPSERT`: `Board`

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
