# Spec: Per-workspace teams (personas stay global)

**Status:** Ready for implementation · **Author:** Mateo (Tech Lead) · **Backend:** David (`backend/`) · **Frontend:** Ada (`frontend/`) · **QA:** Maya (`docs/qa/per-workspace-teams-report.md`)
**Baseline:** `main` @ `078d3a4`. Both `cd backend && go test -count=1 ./...` and `cd frontend && npm run lint` pass on it. Every `file:line` below refers to that commit. Line numbers are hints; find code by symbol name (see Rollout for uncommitted work in progress in the same files).
**Terminology:** a "workspace" in the UI is a `domain.Board` in the backend. They are the same thing.

---

## OPEN DECISIONS FOR OPERATOR

Each item below has a recommended default. Implementation goes ahead with that default unless the Operator overrides it.

1. **What does a new workspace start with? (product trade-off)**
   - **Recommended:** the new workspace gets an independent **copy of the current workspace's active team**, and that copy is made active. If the current workspace has no active team, the new one starts empty. This keeps today's behavior, where the UI already hands the current team to a new workspace (`frontend/src/store/useBoardStore.ts:449`), but the copy is no longer shared with the original.
   - **Alternative:** always start empty, and the Operator builds a team in Studio.
   - **Cost to switch:** one line in the frontend (stop sending `starterTeamId`), plus updating `backend/internal/api/e2e_test.go:68`, which relies on the starter team.
2. **Deleting a workspace: what happens to its teams? (irreversible)**
   - `DELETE /api/workspaces/{id}` exists, but the UI never calls it. The UI only archives workspaces, and archiving keeps the teams.
   - **Recommended:** delete the workspace's teams along with it, the same way its nodes, chat and inbox are deleted.
   - **Alternative:** move the teams to the default workspace. This loses no data but clutters the default workspace.
3. **What does "current workspace" mean for legacy calls that name no workspace?**
   - The server does not track which workspace a browser is viewing.
   - **Recommended:** use `?workspaceId=` if present, then the request body's `workspaceId`, then the **default workspace**. The default workspace is the first non-archived workspace, or the first workspace if all are archived.
   - The new frontend only calls the scoped routes, so this rule only affects stale browser tabs and scripts.

---

## 0. Discovery summary: how teams leak today

- **Storage of teams.** All teams live in one global list, `WorkspaceSnapshot.Teams` (`backend/internal/domain/models.go:348`). `AgentTeam` (`models.go:107`) has no field saying which workspace owns it.
- **The active team is already stored per workspace,** in `Board.ActiveTeamID` (`models.go:306`).
  - The server sets it in `POST /api/workspaces/{id}/active-team` (`backend/internal/api/server.go:1576`).
  - The UI derives it in `useBoardStore.ts:172`.
  - Which workspace is open is client-only state and is not saved across reloads (`useBoardStore.ts:132`).
- **Persistence.** The whole hub state is one JSON document (`persistedState`, `backend/internal/store/store.go:24`). It is written either to a file or to `hub_state_snapshots.state` (`backend/internal/store/postgres.go:82`).
  - The SQL tables `teams`, `team_members` and `workspaces` (`backend/migrations/0001_init.sql:82-121`) are never read or written.
  - **So no SQL migration is needed.**
- **Places where one workspace can see another workspace's teams.** Each of these must be closed:

| # | Where | Leak |
|---|---|---|
| L1 | `findTeam` `backend/internal/orchestrator/engine.go:153` | Falls back to `teams[0]` of the **global** list. |
| L2 | `BuildOrchestratorPrompts` `orchestrator/brain.go:558,582`, fed by `server.go:867` | The AI prompt's `ACTIVE TEAM` is looked up across all workspaces, and `ALL TEAMS` lists every workspace's teams. |
| L3 | Switch-team handling at `engine.go:1209` and `orchestrator/ai_executor.go:131` | Can make another workspace's team active. |
| L4 | `handleSetActiveTeam` `server.go:1576` | Accepts any team ID. |
| L5 | `handleSuggestions` `server.go:1172` | Falls back to the global `snap.Teams[0]`. |
| L6 | `buildDispatchPayload` `backend/internal/scheduler/scheduler.go:111-127` | Looks up a member's autonomy, instructions and guardrails across every team. |
| L7 | `handleImportWorkspace` `server.go:627`; `handleExportWorkspace` `server.go:598` | Import **overwrites every team** in the hub; export includes all teams. |
| L8 | Frontend | Studio receives all teams (`frontend/src/App.tsx:476`). `createNewBoard` makes the new workspace share the current team (`useBoardStore.ts:449,457`). The offline simulator falls back with `?? teams[0]` (`frontend/src/engine/simulator.ts:281,1293`). `createBlankBoard` defaults to `'team-moot-court'` (`frontend/src/data/presets.ts:1068`). |

---

## (a) Files and symbols to change

### BACKEND (David, `backend/`)

| File | Symbol | Change |
|---|---|---|
| `backend/internal/domain/models.go` | `AgentTeam` | Add ``WorkspaceID string `json:"workspaceId"` ``. |
| `backend/internal/domain/teams.go` (new) | `(WorkspaceSnapshot) TeamsForWorkspace(workspaceID string) []AgentTeam` | Returns a new slice of that workspace's teams, in snapshot order. Nested slices are shared, so treat the result as read-only. |
| | `(*WorkspaceSnapshot) ReplaceTeams(updated []AgentTeam)` | Overwrites teams by ID and keeps each stored `WorkspaceID`. Ignores unknown IDs. It never appends and never deletes. |
| | `(WorkspaceSnapshot) DefaultWorkspaceID() string` | First non-archived board, else first board, else `""`. |
| | `CloneTeam(t AgentTeam) AgentTeam` | Deep copy of `Members`, each member's `SkillIDs`, and `Guardrails`. |
| `backend/internal/store/migrate_teams.go` (new) | `migrateTeamsToWorkspaces(snap *domain.WorkspaceSnapshot) (changed bool)` | See §d. |
| `backend/internal/store/store.go` | `New`, load branch | Run the migration after `loaded.Snapshot.Normalize()` (:118). After `s.snapshot = loaded.Snapshot` (:130), if anything changed, call `flushLocked()` and log `[store] scoped N teams to workspaces (M copies)`. |
| `backend/internal/store/presets.go` | `DefaultTeams` (:411) | Set `WorkspaceID` to `board-moot-court`, `board-indie-film` and `board-checkout-v2` respectively. |
| `backend/internal/api/server.go` | `registerRoutes` (:140-144) | Add the 4 scoped routes from §c. Rename the legacy route wildcard `{id}` to `{teamId}`, so that `{id}` always means a workspace. |
| | `handleListTeams` :1512, `handleSaveTeam` :1516, `handleDeleteTeam` :1555 | Serve both the scoped and the legacy routes. Resolve scope as in §c. On update, never change the owning workspace. Look up the existing team inside `Mutate`. |
| | `handleSetActiveTeam` :1576 | Look up the team only in `snap.TeamsForWorkspace(id)`; otherwise return 404 (fixes L4). |
| | `handleCreateWorkspace` :209 | Read `starterTeamId`, accepting the legacy `activeTeamId` as an alias. Inside the same `Mutate`: create the board with `CreateBlankBoard(name, "")`, clone the source team with a new team ID and new member IDs, set its `WorkspaceID` to the new board's ID, and make it active. |
| | `handlePatchWorkspace` :244 | When `body.Board` replaces the whole board, keep the previous `ActiveTeamID` if the new one is non-empty and not owned by `id` (invariant I2). |
| | `handleDeleteWorkspace` :330 | Also remove teams whose `WorkspaceID == id`, but only when the board is actually removed (OD2). |
| | `handleExportWorkspace` :586 | Set `teams` to `snap.TeamsForWorkspace(id)` and `schemaVersion` to 5. |
| | `handleImportWorkspace` :604 | Replace `snap.Teams = body.Teams` (:627). Instead, append a `CloneTeam` of each bundle team with a new team ID and `WorkspaceID = imported.ID`, keeping member IDs. Remap `imported.ActiveTeamID` from old ID to new ID, or `""` if not found (fixes L7). |
| | `handleOrchestratorMessage` :640 | At :733, pass `snap.TeamsForWorkspace(id)`. At :740, use `snap.ReplaceTeams(result.UpdatedTeams)`. In the responses at :726 and :751, return `teams` as `s.store.Snapshot().TeamsForWorkspace(id)`. |
| | `runDetachedOrchestratorTurn` :784 | At :867, use `Teams: fullSnap.TeamsForWorkspace(wsID)` (fixes L2). At :911 and :917, pass `snap.TeamsForWorkspace(wsID)`. At :914 and :920, use `snap.ReplaceTeams(...)`. |
| | `handleSuggestions` :1157 | Use the scoped list. Fall back to the first team **of this workspace** (fixes L5). |
| | `handleCloseGoal` :1179 | Look up the team name in `snap.TeamsForWorkspace(id)`. |
| `backend/internal/scheduler/scheduler.go` | `buildDispatchPayload` :111 | Iterate `snap.TeamsForWorkspace(workspaceID)` (fixes L6). |
| `backend/internal/orchestrator/*` | — | **No signature changes.** Passing scoped teams in makes these workspace-local: `findTeam` (L1), switch-team (L3), add/update member (`engine.go:1336,1383`, `ai_executor.go:1091`), and the prompt roster (L2). Optional: rename the label `ALL TEAMS:` at `brain.go:587` to `WORKSPACE TEAMS:`. |
| `backend/migrations/` | — | **No change.** Do not add a `0002` migration; the SQL `teams` table is unused. |

> **Critical:** once teams are scoped, `result.UpdatedTeams` holds only one workspace's teams. Any leftover `snap.Teams = result.UpdatedTeams` would delete every other workspace's teams. Always use `ReplaceTeams`.

- **Intentionally unchanged:** `handleGetState` (:193), `handleBrowserWS` (:1971) and `handleResetPresets`. The snapshot stays global (see §c).
- **Optional nearby fix for an existing bug:** in `runDetachedOrchestratorTurn`, call `s.hub.BroadcastAll(protocol.EventSnapshot, s.store.Snapshot())` when `result.UpdatedTeams != nil`. Today, members that the AI adds asynchronously never reach open clients until they reload.

### FRONTEND (Ada, `frontend/`)

| File | Symbol | Change |
|---|---|---|
| `frontend/src/types/board.ts` | `AgentTeam` (:114) | Add `workspaceId: string`. Add `export type TeamInput = Omit<AgentTeam, 'id' \| 'workspaceId'> & { id?: string };` |
| `frontend/src/lib/api.ts` | `createWorkspace` (:236) | Signature `(name, starterTeamId?)`; send body `{ name, starterTeamId }`. |
| | `saveTeam` (:347) | Signature `(workspaceId, team: TeamInput)`. Call `POST /api/workspaces/${workspaceId}/teams`, or `PUT …/teams/${team.id}` when the team has an ID. |
| | `deleteTeam` (:352) | Signature `(workspaceId, teamId)`; call `DELETE /api/workspaces/${workspaceId}/teams/${teamId}`. |
| | `listWorkspaceTeams` (new) | Signature `(workspaceId)`; call `GET /api/workspaces/${workspaceId}/teams`. |
| | `sendOrchestratorMessage` (:290) | The response's `teams` is now scoped to the workspace. The type is unchanged. |
| `frontend/src/store/useBoardStore.ts` | `mergeWorkspaceTeams(all, workspaceId, scoped)` (new) | Module-level helper: `[...all.filter(t => t.workspaceId !== workspaceId), ...scoped]`. |
| | `workspaceTeams` memo (new) | `teams.filter(t => t.workspaceId === activeBoard?.id)`. Return it from the hook. |
| | `activeTeam` (:172) | Resolve it from `workspaceTeams`, so a stale or foreign ID gives `undefined`. |
| | `sendOrchestratorMessage` (:754) | **Hub:** at :787, call `setTeams(prev => mergeWorkspaceTeams(prev, res.board.id, res.teams))`. Merge into the workspace the request was sent for, not the currently open one, because the user may have switched meanwhile. **Offline:** inside the updater, pass `teams.filter(t => t.workspaceId === b.id)` to `processOrchestratorMessage` (:816), and merge `nextTeams` into `b.id` (:823). |
| | `createNewBoard` (:445) | **Hub:** `createWorkspace(clean, activeTeam?.id)`, then `listWorkspaceTeams(fresh.id)`, then merge the teams, add the board, and select it. **Offline:** call `createBlankBoard(clean, '')`. Append a local copy of `activeTeam` to `teams`, with `id: uid('team')`, `workspaceId: fresh.id` and each member's ID set to `uid('mem')`. Set that copy as the board's `activeTeamId`. |
| | `saveTeam` (:1149) | Call `hubApi.saveTeam(activeBoard.id, team)`. Offline, stamp `workspaceId: activeBoard.id`. The parameter type becomes `TeamInput`. |
| | `deleteTeam` (:1170) | Guard on `workspaceTeams.length <= 1`. Call `hubApi.deleteTeam(activeBoard.id, teamId)`. |
| | `activateTeamOnBoard` (:1134) | Look up the toast's team name in `workspaceTeams`. |
| | `exportBoardJson` (:1274) | Export `teams: workspaceTeams` with `schemaVersion: 5`. |
| `frontend/src/data/ideCatalog.ts` | `INITIAL_TEAMS` (:844) | Add `workspaceId` matching the preset boards: `board-moot-court`, `board-indie-film`, `board-checkout-v2`. |
| `frontend/src/data/presets.ts` | `createBlankBoard` (:1068) | Change the default to `activeTeamId = ''` (was `'team-moot-court'`). |
| `frontend/src/App.tsx` | `<StudioModal>` (:470) | Pass `teams={store.workspaceTeams}` and the new props `workspaceId={activeBoard.id}` and `workspaceName={activeBoard.name}`. Leave `<TopBar teams={store.teams}>` (:316) global, because it shows each workspace's active team by its globally unique ID. |
| `frontend/src/components/StudioModal.tsx` | `StudioModalProps` (:44) | Add `workspaceId` and `workspaceName`. `onSaveTeam` takes a `TeamInput`. Add a `useEffect` that resets `editingTeamId` and `editingMemberId` when `workspaceId` changes. Change the "Your Teams" header (:531) to "Teams in {workspaceName}", and update the empty state (:544) to match. Add the hint "Shared across all workspaces" to the Library tab. |

**No change needed:** `TopBar.tsx`, `WorkspaceDrawer.tsx` (:401 already receives the scoped `activeTeam`), `CanvasViewport.tsx`, `FilesExplorerModal.tsx`, and `engine/simulator.ts` (its callers pass scoped teams).

---

## (b) Data model

```go
// backend/internal/domain/models.go
type AgentTeam struct {
    ID          string `json:"id"`
    WorkspaceID string `json:"workspaceId"` // owning Board.ID; set by the server, immutable after create
    // …existing fields unchanged
}
// Board.ActiveTeamID (`json:"activeTeamId"`) is unchanged: it already lives on the workspace.
```
```ts
// frontend/src/types/board.ts
export interface AgentTeam { id: string; workspaceId: string; /* …unchanged */ }
export type TeamInput = Omit<AgentTeam, 'id' | 'workspaceId'> & { id?: string };
```

**Invariants**
- **I1.** Every team's `workspaceId` is the ID of an existing board. The migration in §d enforces this at startup, and every write handler enforces it afterwards.
- **I2.** `Board.activeTeamId` is either `""` or the ID of a team with `workspaceId == board.id`.
  - Code that reads the active team only ever searches `TeamsForWorkspace`.
  - So a stale ID finds nothing; it can never surface a team from another workspace.
- **I3.** Team IDs are unique across the whole hub. This keeps `/api/teams/{teamId}` and the TopBar lookups unambiguous.
  - Member IDs are unique within a workspace.
  - After the migration, the same member ID can appear in more than one workspace. That is harmless because every lookup is scoped.
- **I4.** Personas and skills stay global. `WorkspaceSnapshot.Personas` and `Skills` and the `/api/library/*` routes are unchanged.
  - `TeamMember.PersonaID` and `SkillIDs` point at them.
  - The scheduler reads persona instructions at dispatch time (`scheduler.go:82-88`). So editing a persona updates every workspace that uses it, as today. Personas work as templates.

**Persistence:** no schema change. `workspaceId` is just a new key inside the JSON snapshot (the file or `hub_state_snapshots.state`).

---

## (c) API contract

**How workspace scope is decided**
- **Scoped routes.** Everything under `/api/workspaces/{id}/…` applies to workspace `{id}`.
  - It only acts on that workspace's teams.
  - It only returns teams with `workspaceId == {id}`.
  - An unknown `{id}` returns `404`.
- **Legacy routes.** `/api/teams…` keep working.
  - Their scope is `?workspaceId=`, then the body's `workspaceId` (POST/PUT only), then `DefaultWorkspaceID()` (OD3).
  - If the caller names a workspace that does not exist, the response is `400`.
  - If the team ID already exists, the team's own `workspaceId` always wins. Teams never move between workspaces.
- **Global endpoints stay global, by design.** `GET /api/state` and the WebSocket `SNAPSHOT` event keep their shape and still return all teams. Each team now carries `workspaceId`, and the client filters. Reasons:
  - The hub has a single operator and no per-workspace permissions.
  - The TopBar shows every workspace's active team.
  - `Hub.BroadcastAll` sends one payload to every socket.
  - Revisit this if per-workspace permissions are added.
- **Errors** keep the existing `{"error": "…"}` body.

| Method & path | Request | Response | Notes |
|---|---|---|---|
| `GET /api/workspaces/{id}/teams` | — | `200 AgentTeam[]` | **New.** |
| `POST /api/workspaces/{id}/teams` | `TeamInput` | `200 AgentTeam` | **New.** `workspaceId` is always set to `{id}`. `400` if the name is empty. `404` if the body's `id` belongs to another workspace. |
| `PUT /api/workspaces/{id}/teams/{teamId}` | `TeamInput` | `200 AgentTeam` | **New.** `404` if the team belongs to another workspace. An unknown ID creates the team in `{id}` (the same upsert as today). |
| `DELETE /api/workspaces/{id}/teams/{teamId}` | — | `200 {"deleted": teamId}` | **New.** `404` if the team is not in `{id}`. Clears the workspace's `activeTeamId` if it pointed at this team. |
| `POST /api/workspaces/{id}/active-team` | `{"teamId"}` | `200 Board` | Existing. Now returns `404` if the team is not in `{id}`. |
| `POST /api/workspaces` | `{"name", "starterTeamId"?, "activeTeamId"?}` | `201 Board` (unchanged) | The starter team is deep-copied into the new workspace with new team and member IDs, and made active. `activeTeamId` is a deprecated alias for `starterTeamId`. An unknown ID is ignored. |
| `DELETE /api/workspaces/{id}` | — | `200 {"deleted"}` | Also deletes the workspace's teams (OD2). |
| `POST /api/workspaces/{id}/orchestrator/messages` | unchanged | `teams` is now scoped to `{id}` | The client must merge these teams, not replace its list with them. |
| `GET /api/workspaces/{id}/export` | — | `schemaVersion: 5`, scoped `teams` | |
| `POST /api/workspaces/import` | bundle, v4 or v5 | `201 {board, snapshot}` | Bundle teams are **appended** as copies owned by the new workspace. Other teams are not touched. |
| `GET /api/teams` *(legacy)* | `?workspaceId=` | `200 AgentTeam[]` for the resolved workspace | Previously returned all teams. |
| `POST /api/teams` *(legacy)* | `AgentTeam` | `200 AgentTeam` | Workspace chosen by the legacy scope rule above. |
| `PUT /api/teams/{teamId}` *(legacy)* | `AgentTeam` | `200 AgentTeam` | An existing team stays in its own workspace. |
| `DELETE /api/teams/{teamId}` *(legacy)* | — | `200 {"deleted"}` | Unchanged. |

```http
POST /api/workspaces/board-18c2f/teams
{"name":"Core Platform","domain":"Engineering","mission":"…","autonomyPolicy":"balanced",
 "collaborationMode":"parallel","members":[],"guardrails":[]}

200 {"id":"team-3fa1c2d9","workspaceId":"board-18c2f","name":"Core Platform", …}
```

---

## (d) Migration (non-destructive and idempotent)

The migration runs on every startup, inside `store.New`, on the snapshot just loaded from disk. It runs **before** the HTTP server starts, so nothing else can touch the data at the same time.

`migrateTeamsToWorkspaces(snap)` walks the teams that existed before it started, in snapshot order. Boards are also taken in snapshot order, archived boards included.
1. If there are no boards, do nothing.
2. If a team is already scoped (its `workspaceId` is an existing board's ID), skip it.
3. Otherwise, let `refs` be the boards whose `activeTeamId == team.id`.
   - **No referencing boards:** set `team.workspaceId = DefaultWorkspaceID()`.
   - **One or more:** the original team keeps its ID and goes to `refs[0]`.
   - For each later board `B` in `refs`, append `CloneTeam(team)` with ID `team.id + "--" + B.id` and `workspaceId = B.id`, then set `B.activeTeamId` to that copy's ID.
   - **Member IDs are kept** in the copies, so agent pods already on `B` (`CanvasNode.MemberID`) still find their member.
4. If anything changed, call `flushLocked()` and log one line. Today the load path never saves (`store.go:130`).

| Before | After |
|---|---|
| Boards `W1(active=T)`, `W2(active=T)`, `W3(archived, active=T)`, `W4(active="")`; teams `T`, `U` | `T` owned by W1; `U` owned by W1 (the first non-archived board); `T--W2` owned by W2; `T--W3` owned by W3. `W2.active=T--W2`, `W3.active=T--W3`. |

**Guarantees**
- **Never deletes.** Every original team, member and ID survives. The migration only:
  - adds `workspaceId`,
  - appends copies,
  - repoints the `activeTeamId` of the second and later referencing boards at their own copy.
  The team count afterwards equals the count before plus the number of copies.
- **Idempotent.** A second run changes nothing, because every team is now scoped.
  - Copy IDs are deterministic.
  - So re-running on the same legacy input gives identical output, for example after a restart that happens before anything is saved.
- **Traceable.** A copy's ID records which team it came from and which workspace it belongs to.
- **Safe to roll back.**
  - An older binary does not know `workspaceId`, so it drops the field when it next saves. It then shows every team, copies included, to all workspaces. Nothing is lost.
  - Upgrading again re-runs this migration and reaches the same result, because each copy is referenced only by its own board.
- **Orphans.** A team whose `workspaceId` points at a deleted board is treated as unscoped (rule 3).
- **Postgres.** The snapshot row is overwritten in place. A routine `pg_dump` before upgrading is recommended but not required.

**Known limitation (accepted).** Suppose the operator switched a workspace to a different team before upgrading, and the migration then assigned the old team to another workspace. Pods spawned from that old team won't find their member among this workspace's teams. For those pods the scheduler falls back to safe defaults:
- autonomy `ask_risky`,
- the guardrails of the workspace's active team,
- no member-specific custom instructions.

---

## (e) Behavior

**Switching workspaces** happens only on the client and needs no new server calls.
- `selectBoard(id)` recomputes `workspaceTeams` and `activeTeam` by filtering `teams` on `workspaceId` and reading that board's `activeTeamId`, which the server already stores per workspace.
- The WebSocket reconnects to `/ws/workspaces/{id}`, as it does today.
- Studio lists only that workspace's teams and resets any open team or member editor.
- The orchestrator, suggestions and scheduler for `{id}` only ever see `{id}`'s teams.
- The persona and skill Library looks the same in every workspace.
- A response that arrives after a switch is merged into the workspace it was sent for.
- Which workspace is open is still not saved across reloads. That is unchanged.

**Creating a workspace: recommended starter copy (OD1).**
- `createNewBoard` sends `starterTeamId = activeTeam?.id`.
- The server deep-copies that team into the new workspace and makes it active. The copy gets a new team ID and new member IDs, and keeps the same personas, skills and guardrails.
- If there is no active team, the new workspace starts empty.
- **Why this default:**
  - It keeps today's one-click, ready-to-use new workspace.
  - There is a single, atomic copy path on the server.
  - Legacy callers that send `activeTeamId`, including `e2e_test.go:68`, keep working.
  - The copies are fully independent.
- **Rejected default (start empty):** it forces the Operator to rebuild the same squad for every repo, and getting that convenience back would need new "copy team" UI.

**Other cases**
- Archiving keeps the workspace's teams, so they come back on restore.
- The "Main Workspace" that is auto-created when the last active workspace is archived (`server.go:310`) starts empty.
- A fresh hub without sim mode still has 1 workspace and 0 teams, as today.
- With the sim seed or `reset-presets`, each preset team is owned by its preset workspace.

---

## (f) Test plan (Maya)

- **Report:** `docs/qa/per-workspace-teams-report.md`.
- **Gate:** `make test` must pass. It runs `cd backend && go test -count=1 ./...` and `cd frontend && npm run lint`.
- **Baseline reproduction (before the fix):** on the `main` build, do step 2 of the manual checklist. "QA Only" appears in every workspace's Studio. Record this in the report as the "before" evidence.

**1. Automated tests.** David adds these; Maya confirms they exist and pass. The names are suggestions.

| File | Test | Asserts |
|---|---|---|
| `backend/internal/domain/teams_test.go` | `TestTeamsForWorkspace`, `TestReplaceTeamsNeverAppendsOrDeletes`, `TestDefaultWorkspaceIDSkipsArchived`, `TestCloneTeamIsDeep` | Each helper behaves as specified. Changing a clone's members or guardrails leaves the source untouched. |
| `backend/internal/store/migrate_teams_test.go` | `TestMigrateCopiesSharedTeamPerReferencingWorkspace` | The §d table: covers the archived board, kept member IDs and repointed `activeTeamId`. |
| | `TestMigrateUnreferencedTeamGoesToDefaultWorkspace` | Includes the case where the first board is archived. |
| | `TestMigrateIsIdempotentAndDeterministic` | Running twice gives JSON-equal output. Two runs on separate copies of the same legacy input produce identical IDs. |
| | `TestMigrateRehomesOrphanTeam`, `TestMigrateNeverDeletes` | Team count = before + copies. Every original ID is still present. |
| | `TestStoreNewMigratesLegacyFileAndFlushes` | Write legacy JSON through `FilePersistence` and call `New`: the file now has `workspaceId`. A second `New` changes nothing. |
| `backend/internal/store/store_test.go` | `TestDefaultTeamsOwnedByDefaultBoards` | Each team in `DefaultTeams()` is owned by the board whose `ActiveTeamID` points at it. |
| `backend/internal/api/team_scope_test.go` (new) | `TestTeamsDoNotLeakAcrossWorkspaces` | With two workspaces, A and B: scoped list; legacy list for the default workspace and with `?workspaceId=`; a non-existent scope gives 400; PUT, DELETE and active-team on another workspace's team give 404 and change nothing; the orchestrator response's `teams` all have `workspaceId == A`; sending `switch team to <A's team>` to B leaves B's `activeTeamId` unchanged on both paths (sim mode tests the synchronous path; non-sim mode tests the background path, which with no AI backend falls back to `ProcessMessage` — poll until `orchestratorThinking` is false. Use `t.Setenv` to blank `ANTHROPIC_API_KEY`, `GEMINI_API_KEY` and `OPENAI_API_KEY`; otherwise auto mode picks them up (`resolveDirectProvider`, `brain.go:164`) and the test makes a real LLM call); suggestions use A's team; export contains only A's teams; import adds teams without touching B's; deleting a workspace also deletes its teams (OD2). |
| | `TestCreateWorkspaceClonesStarterTeam` | The copy has new team and member IDs. Editing the copy leaves the source unchanged. |
| `backend/internal/scheduler/scheduler_test.go` | `TestBuildDispatchPayloadUsesOwnWorkspaceTeam` | A and B contain the same member ID (a migration copy) with different guardrails and autonomy; the dispatch payload uses B's. |

**2. Static leak check**
```bash
cd backend && grep -nE '\.Teams\b' internal/api/*.go internal/scheduler/*.go | grep -v _test.go
```
Every remaining hit must be one of these:
- a write (append, `ReplaceTeams`, or the cascade delete),
- a lookup by team ID, used either to check ownership in the save/delete handlers or to find the starter team in `handleCreateWorkspace`,
- the `body.Teams` loop in import.

Anything that lists teams without scoping is a leak. This is the only guard for the background orchestrator turn's AI-prompt input at `server.go:867`, which tests can't reach without an AI backend.

**3. Manual check with the sim seed (3 workspaces, 3 teams).** On a fresh state file, complete the setup wizard once.

> Always pass `--pid-file` (as below). Without it, `teef start --foreground` writes `~/.teef/teef.pid` and deletes it on exit (`backend/cmd/teef/main.go:160-161`). That breaks `teef stop` and `teef status` for any real hub the Operator has running.
```bash
# Terminal 1: hub with no auth, file persistence, isolated state
cd backend && go run ./cmd/teef start --foreground --no-auth --no-sidecar --sim \
  --state-file /tmp/teef-qa/sim.json --pid-file /tmp/teef-qa/sim.pid --addr :8090 --public-url http://localhost:8090
# Terminal 2: UI at http://localhost:3000
cd frontend && VITE_HUB_URL=http://localhost:8090 npm run dev
```
1. In Studio → Teams, each workspace shows only its preset team (Moot Court, Indie Film, Full-Stack).
2. Create "QA Only" in Checkout v2. It does not appear in the other workspaces' Studio, chat replies or suggestions. After a reload it is still only in Checkout v2.
3. Rename a member in Checkout v2. Nothing changes in the other workspaces.
4. In the Moot Court chat, send `switch team to Indie Film Production Crew`. The active team does not change.
5. In the Moot Court chat, send `Add a QA engineer named Zed`. Zed appears only in Moot Court's team.
6. While in Checkout v2, create a new workspace. It has its own "Full-Stack Product Squad" copy with a different ID. Edit the copy; the original is unchanged.
7. Edit a Library persona. The change shows on members in every workspace, because personas are global templates.
8. Export a workspace: the file has `schemaVersion: 5` and only this workspace's teams. Import it: the new workspace has its own teams, and the other workspaces' team lists are unchanged.
9. Archive a workspace that has teams, then restore it. Its teams are intact.
10. Send a chat message in workspace A, then switch to B before the reply arrives. B's team list is unchanged.
11. Open Studio in A, start editing a team, close Studio, switch to B and reopen Studio. The editor is closed and only B's teams are listed.

API spot checks, with `H=http://localhost:8090`:

| Call | Expected |
|---|---|
| `POST $H/api/workspaces/<A>/active-team -d '{"teamId":"<B team>"}'` | 404 |
| `PUT $H/api/workspaces/<A>/teams/<B team>` | 404 |
| `GET $H/api/teams` | default workspace's teams only |
| `GET "$H/api/teams?workspaceId=<B>"` | B's teams only |
| `POST "$H/api/teams?workspaceId=nope"` | 400 |

**4. Upgrade from real legacy state (`main` @ `078d3a4`, or any commit from before this change).** The snippets work in both bash and zsh.
```bash
# Terminal A: legacy hub (stop it later with Ctrl-C)
git worktree add /tmp/teef-legacy 078d3a4
cd /tmp/teef-legacy/backend && go run ./cmd/teef start --foreground --no-auth --no-sidecar \
  --state-file /tmp/teef-qa/legacy.json --pid-file /tmp/teef-qa/legacy.pid --addr :8091 --public-url http://localhost:8091
```
```bash
# Terminal B: seed one team shared by 3 workspaces (one of them archived) and one unreferenced team
H=http://localhost:8091
jid() { python3 -c 'import json,sys; d=json.load(sys.stdin); print((d[0] if isinstance(d,list) else d)["id"])'; }
W1=$(curl -s $H/api/workspaces | jid)
W2=$(curl -s -X POST $H/api/workspaces -d '{"name":"W2"}' | jid)
W3=$(curl -s -X POST $H/api/workspaces -d '{"name":"W3"}' | jid)
T=$(curl -s -X POST $H/api/teams -d '{"name":"Shared","members":[{"name":"Ada","role":"FE","cliRuntime":"Claude Code","effortLevel":"high","autonomy":"ask_risky","skillIds":[]}],"guardrails":["g1"]}' | jid)
curl -s -X POST $H/api/teams -d '{"name":"Unreferenced","members":[],"guardrails":[]}' >/dev/null
for W in $W1 $W2 $W3; do curl -s -X POST $H/api/workspaces/$W/active-team -d "{\"teamId\":\"$T\"}" >/dev/null; done
curl -s -X PATCH $H/api/workspaces/$W3 -d '{"archived":true}' >/dev/null
show() { python3 -c 'import json,sys; s=json.load(open(sys.argv[1]))["snapshot"]
for t in s["teams"]: print("team", t["id"], "->", t.get("workspaceId"), [m["id"] for m in t["members"]])
for b in s["boards"]: print("board", b["id"], "active=", b["activeTeamId"], "archived=", b.get("archived", False))' "$1"; }
```
Next:
1. Stop the legacy hub (Ctrl-C).
2. Run `show /tmp/teef-qa/legacy.json > /tmp/teef-qa/before.txt`.
3. Start the **new** build on the same file: `cd backend && go run ./cmd/teef start --foreground --no-auth --no-sidecar --state-file /tmp/teef-qa/legacy.json --pid-file /tmp/teef-qa/new.pid --addr :8091 --public-url http://localhost:8091`. Stop it.
4. Run `show … > boot1.txt`.
5. Start and stop the new build again, then run `show … > boot2.txt`.
6. Run `diff /tmp/teef-qa/boot1.txt /tmp/teef-qa/boot2.txt && echo IDEMPOTENT`.

Expected results:
- `boot1.txt` lists 4 teams:
  - `Shared` and `Unreferenced`, both owned by W1,
  - `<Shared id>--<W2>` owned by W2,
  - `<Shared id>--<W3>` owned by W3.
- Each workspace is active on its own copy.
- Ada has the same member ID in all three copies.
- Every team ID in `before.txt` is still present.
- The diff is empty.
- Clean up with `git worktree remove /tmp/teef-legacy`.

**Pass criteria**
- No UI surface, and no response from `/api/workspaces/{id}/…`, ever shows a team whose `workspaceId` is not `{id}`.
- The migration loses nothing.
- `make test` is green.

---

## Out of scope (existing issues, noted only)
- Import still **overwrites the hub's personas, skills and devices** (`server.go:621,624,630`).
- Which workspace is open is not saved across reloads (`useBoardStore.ts:132`).
- The SQL tables `teams`, `team_members` and `workspaces` are unused. Leave them alone.
- When `activeTeamId` is empty, `findTeam` silently uses the workspace's first team, while the UI shows "No team selected". This inconsistency predates this work and is kept, now limited to the workspace.
- `handleDeleteWorkspace` returns 200 even when it refuses to delete the last workspace.

## Rejected alternatives
- **Sending each workspace its own WebSocket snapshot.** This would turn `BroadcastAll` into per-workspace payloads and break the TopBar's display of other workspaces' teams. It adds no security on a single-operator hub.
- **A composite key (workspaceId, teamId), with copies sharing team IDs.** This makes `/api/teams/{teamId}` ambiguous and complicates lookups in the client.
- **New member IDs for migration copies.** This would require rewriting `CanvasNode.MemberID` on boards and archived goals. Scoped lookups already make repeated member IDs harmless.
- **Filtering inside the orchestrator package.** This duplicates the boundary, and callers would still need to merge `UpdatedTeams` by ID. One boundary (`TeamsForWorkspace` plus `ReplaceTeams`) is enough.

## Rollout and handoff
- `teef` embeds the frontend (`make build-web` copies it into `backend/webdist`), so the backend and frontend always ship together. Merge David's and Ada's work together.
  - A browser tab left open from before the upgrade may show an incomplete team list until it reloads.
  - Server data is not affected.
- **Coordination risk for Ada.** This checkout contains someone else's uncommitted "responsive tidy" work: `tidyLayout` in `frontend/src/store/useBoardStore.ts`, the `onTidyLayout` handler in `frontend/src/App.tsx`, and the new directory `frontend/src/lib/tidy/`.
  - These are the same files Ada will edit.
  - Build on top of that work; don't overwrite it or revert it.
  - Find code by symbol name. Line numbers here come from `078d3a4`; the uncommitted work shifts `useBoardStore.ts` by about 29 lines after `tidyLayout` and `App.tsx` by 1 line after line 339.
- **Order of work:**
  1. David lands `domain/teams.go`, the migration and the routes first. The contract above is final.
  2. Ada builds against that contract in parallel.
  3. Maya runs §f on the combined branch.
