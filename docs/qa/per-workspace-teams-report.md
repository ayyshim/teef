# QA Report: Per-workspace teams

**QA:** Maya · **Date:** 2026-11-28 · **Spec:** `docs/specs/per-workspace-teams.md`
**Tree under test:** branch `feat/per-workspace-teams` (worktree `.worktrees/per-workspace-teams`), with David's and Ada's work not yet committed, on top of `df8b085`.

## Verdict

**Ready to merge.** Teams no longer leak between workspaces. The normal upgrade migrates correctly, and running it twice changes nothing. BUG-1 (rollback duplicate ID) is fixed.

| # | Check | Result |
|---|---|---|
| 1 | Isolation (API + UI) | PASS |
| 2 | Active team kept per workspace; orchestrator roster scoped | PASS |
| 3 | Migration: no data loss, copies placed as specified, idempotent | PASS (BUG-1 fixed) |
| 4 | Personas stay global | PASS |
| 5 | Legacy unscoped API fallback | PASS |
| 6 | `make test` + `vite build` | PASS |
| 7 | Diff hygiene | No whole-file churn. Nits below. |

## BUG-1 (medium, FIXED): a re-upgrade after a rollback can give two teams the same ID

- **Status:** FIXED. `migrate_teams.go` now tracks every existing team ID and gives a copy a deterministic suffix (`<teamId>--<boardId>--2`, `--3`, ...) when the plain copy ID is already taken.
- **Verified:** with the `QA_REPRO` skip removed, `TestQAMigrateDoesNotDuplicateExistingCopyID` and `TestMigrateRollbackThenReapply` pass, and so does `go test -race -count=3` on the store, api, scheduler and domain team tests.

- **Where:** `backend/internal/store/migrate_teams.go:46`. `cp.ID = teamID + "--" + board.ID` is appended without checking whether a team with that ID already exists.
- **Cause:** the older binary drops `workspaceId` when it saves. If the operator then points W2 back at `T`, the next upgrade creates `T--W2` again. The old `T--W2` is also given back to W2.
- **Impact:** W2 lists two teams with the same ID. In Studio this causes duplicate React keys, so edits only reach the first one. `/api/teams/{teamId}` becomes ambiguous. This breaks invariant I3, and the spec's claim that rollback is safe.
- **Live repro (verified):**
  1. Seed a `078d3a4` hub as in spec §f.4.
  2. Boot the new build. This step is correct.
  3. Boot `078d3a4` again and send `POST /api/workspaces/W2/active-team {"teamId":"T"}`.
  4. Boot the new build again. The log says `scoped 4 teams … (1 copies)`, and `GET /api/workspaces/W2/teams` returns `[T--W2, T--W2]`.
- **Unit repro:** `cd backend && go test -run TestQAMigrateDoesNotDuplicateExistingCopyID ./internal/store`. It now runs by default and passes.
- **Fix suggested at first:** reuse the existing copy. **Fix shipped:** mint a unique suffixed ID instead. This never merges two teams, so no data is lost.

## Evidence

**Tests added by QA** (test files only):
- `backend/internal/api/team_scope_qa_test.go`
  - Active team is kept per workspace across switches, and the prompt roster is scoped.
  - Every cross-workspace path that uses a team ID returns 404 and changes nothing.
  - Legacy fallback order is query, then body, then default workspace. An unknown scope returns 400, and the default workspace skips archived boards.
  - Personas are the same in every workspace.
- `backend/internal/store/migrate_teams_qa_test.go`
  - Invariants I1 and I2 hold after migration.
  - Booting a legacy file twice leaves it byte-for-byte unchanged.
  - BUG-1 regression test.

All the tests the spec asks for in §f.1 exist and pass. `go test -race -count=5` on the team and migration tests is clean.

**Isolation.** The static leak check in spec §f.2 is clean. The orchestrator never creates teams, so `ReplaceTeams` cannot drop one. Live API spot checks (from W2 using W1's team) returned the expected codes:

| Call | Got |
|---|---|
| `active-team` | 404 |
| scoped `PUT` | 404 |
| `POST /api/teams?workspaceId=nope` | 400 |

`GET /api/teams` returns only the default workspace's teams.

**UI (checked by reading the code; no browser was available):**
- Studio only gets `workspaceTeams`.
- `activeTeam` is looked up in the current workspace only.
- The team and member editors close when you switch workspace.
- Orchestrator replies are merged into the workspace that sent the request.
- No `/api/teams` calls remain in `frontend/src`.

**Migration (live upgrade from `078d3a4`):**
- **Before:** teams `T` and `U` had no workspace. W1, W2 and W3 (archived) were all active on `T`.
- **After:** `T` and `U` belong to W1. `T--W2` belongs to W2 and `T--W3` to W3, and each workspace is active on its own copy. Member IDs are kept and every original ID survives.
- **Second boot:** the result is identical.

**Regressions:**
- `make test` passes: all Go packages and `tsc --noEmit`.
- `npm run build` passes. The only warning is the existing chunk-size warning.
- The frontend has no test runner.

## Diff hygiene (reported only, not fixed)

- **No whole-file churn and no CRLF.** Whitespace-only changes add up to 55 lines (raw +675/−164, ignoring whitespace +620/−109). Most of it is re-indentation: about 31 lines in `StudioModal.tsx` (Library tabs wrapped in a new container) and re-wrapped callbacks in `useBoardStore.ts`.
- **gofmt:** `backend/internal/api/team_scope_test.go` is now gofmt-clean. `server.go`, `models.go` and `presets.go` were already unformatted at HEAD.
- **Scope:** each handoff's file list includes the other pod's tree. David's lists frontend files, and Ada's lists `server.go`, `teams.go`, `migrate_teams.go` and `brain.go`. Each file's content matches its owner's part of the spec, but both pods should confirm they only touched their own tree.
- **Edits the spec didn't ask for:**
  - `handleOrchestratorMessage`: `boardBefore` and `snapBefore` are now built after the mutate, so `OrchestratorThinkingSteps` and `UpdatedAt` hold the post-mutate values. It looks harmless; the reviewer should confirm.
  - `StudioModal`: a "Create First Team" button, and the delete button is disabled for a workspace's last team.

## Handoff

- **Re-verified:** BUG-1 is fixed, the skip is removed and the test file is gofmt-clean. `go vet`, `go test ./...`, `tsc --noEmit`, `vite build` and the static leak check all pass.
- **Before release:** run the browser checklist in spec §f.3 once.
