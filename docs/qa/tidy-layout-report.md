# QA Report — Responsive Tidy Layout (`frontend/src/lib/tidy/`)

- **Goal:** Responsive Tidy layout · workstream `workstream/responsive-tidy-layout`
- **Engineer under test:** Ada (Frontend Engineer)
- **QA:** Maya · 2026-11-28
- **Verdict:** ✅ **PASS with follow-ups.** No overlaps, dependency order is left-to-right, output is deterministic, and the diff stays in scope. One low-severity defect (QA-TIDY-01) and four recommendations are listed below.

## 1. Pass/fail summary

| # | Check | Result | Notes |
|---|-------|--------|-------|
| 1 | Edge-case tests added (empty, single goal, 10+ goals, deep `dependsOn`, very large pods, many stickies, 800px vs 2560px, repeated Tidy) | ✅ PASS | New file `frontend/src/lib/tidy/layout.edge-cases.test.ts`: 42 tests, 41 pass, 1 tracked `todo` (QA-TIDY-01). |
| 2a | Zero overlapping bounding boxes in all cases | ✅ PASS | Checked in every scenario (see §3). |
| 2b | Dependency order is left-to-right | ✅ PASS (inside goal groups) | Within a goal frame every dependency edge has `source.right < target.x`, and columns strictly increase. Standalone pods follow reading order instead (see O-3). |
| 3a | Typecheck (`tsc --noEmit`) | ✅ PASS | exit 0 |
| 3b | Lint (`npm run lint` → `tsc --noEmit`; the project has no ESLint config) | ✅ PASS | exit 0 |
| 3c | Build (`npm run build`) | ✅ PASS | Built in 1.2s. The only warning is the existing >500 kB chunk warning, which this change didn't introduce. |
| 3d | Tests (`node --test frontend/src/lib/tidy/*.test.ts`) | ✅ PASS | 54 tests: **53 pass, 0 fail, 1 todo**. |
| 4a | Tidy changes limited to `lib/tidy/` plus the call site | ✅ PASS (minor note) | See §4. The wiring covers two files, `App.tsx` (trigger) and `useBoardStore.ts` (`tidyLayout`), which together make up the single call path. |
| 4b | No edits to team/workspace/persona code | ✅ PASS | No team, workspace or persona symbols in the diff. `WorkspaceDrawer.tsx` has **no diff**. |
| 4c | No whitespace-only or reformat churn | ✅ PASS | `git diff --check` is clean. `git diff --stat` equals `git diff -w --stat` for every Tidy file. No +N/−N churn pattern. |

## 2. How to reproduce

```bash
cd frontend
node --test src/lib/tidy/*.test.ts        # Node ≥ 23 (native TS stripping); no extra deps
npx tsc --noEmit -p .                     # typecheck / lint
npm run build
```

Note that `node --test src/lib/tidy/` (a directory argument) fails with `MODULE_NOT_FOUND` on Node 23. Pass a glob or file paths instead. The project has no `test` script; see R-4.

## 3. Coverage added (`layout.edge-cases.test.ts`)

Every scenario runs through the shared `assertInvariants` checker. It requires:

- a finite, positive box for every node, and a finite `fitViewport`
- no overlap between any two non-frame nodes, or between any two frames
- any non-frame that touches a frame is fully contained by it
- goal-group bounds don't overlap each other, every member is inside its group, and **no outside node intrudes** into a goal group (this is stricter than the existing suite)
- **dependencies flow left-to-right:** for each `dependency` edge inside a goal group, `source.x + source.width < target.x`, and pod columns strictly increase in X

| Area | Scenarios |
|------|-----------|
| Empty / single | empty canvas at 800 and 2560 (zeroed bounds, JSON-safe result); only dangling edges; one frameless goal with no pods; one goal + frame + pod (identical output at 800 and 2560); one sticky |
| 10+ goals | 12 goals with frames, diffs, stickies and memory, scattered start positions, at 800 and 2560; every goal keeps its own frame; standalone region sits below the goals; goal columns never decrease from 800 to 2560 in 160px steps; 4 seeded shuffles of node and edge order give byte-identical output |
| Responsive | 12 compact goals: 1 column at 800px, ≥2 columns at 2560px, shorter board, rows fit within 2560px; wide 3–4-column goals correctly fall back to 1 column at 2560px |
| Deep deps | 15-deep inline `dependsOn` chain (inserted in reverse order) gives 15 single-pod columns with an exact `columnGap`; 15-deep chain gated by a diff at every hop; a shortcut edge doesn't pull the deep pod left (longest path); fan-out of 1 → 12 → 1; self-deps and unknown names ignored; a pod reachable only by an edge is pulled into its goal; a pod listed by two goals is placed once; cross-goal edge |
| Large pods | measured 1800×1400 and 900×2200 pods widen their column and push later ones right; a 4000px pod on an 800px viewport (zoom clamps at 0.28); zero, negative, NaN and ∞ sizes fall back to minimums; 6 large standalone pods with 4 docked diffs each |
| Stickies | 60 stacked stickies stay within 800px with no overlap; wide uses fewer rows; packing follows id order; a sticky dropped on a goal frame is evicted; nested operator frames; orphan diff with a dangling `sourceAgentId` |
| Degenerate viewports | width 0, NaN size and zoom, zoom 0, zoom 0.01, zoom 50 |
| Idempotency | 5 back-to-back Tidy runs on a complex board (11 goals, operator frame, standalone pod and diff) are byte-identical at 800 and at 2560; narrow → wide → narrow returns the original layout; re-Tidy mid-animation (t = 0.25/0.5/0.9) converges when frames are title-matched; `layoutBoard` doesn't mutate its inputs |

## 4. Diff audit

Uncommitted working tree at audit time:

```
 M frontend/src/App.tsx                 |  3 +--   (onTidyLayout → store.tidyLayout(canvasSize); drops setTimeout(fitView))
 M frontend/src/store/useBoardStore.ts  | 51 ++++++++---  (import swap + tidyLayout rewired to runResponsiveTidy)
?? frontend/src/lib/tidy/{layout.ts, animate.ts, index.ts, layout.test.ts, layout.edge-cases.test.ts*}
```

`*` is the file QA added. QA changed no implementation code and reformatted no files.

- **Whitespace:** `git diff --check` is clean. Stats are identical with and without `-w`: 41/13 on the two files. The +1883/−1883 `WorkspaceDrawer.tsx` churn has **not recurred**; that file has no diff.
- **Scope:** the `useBoardStore.ts` hunks touch only the `autoTidyBoard` import, the new `lib/tidy` import and the `tidyLayout` callback. The only matches for `team|persona|workspace` are the toast text (`'Workspace auto-tidied'`) and the removed `hubApi.tidyWorkspace` call. ✅
- **Out-of-scope activity seen during the audit (not Tidy, not Ada):** for a time the working tree also had uncommitted changes to `backend/internal/daemon/{discovery,runner,stream_parser,orchestrator_cli}.go`. These were later committed by the operator as `9591dec` and `078d3a4` (CLI flags and stream heartbeats). The whitespace-only lines in `stream_parser.go` are gofmt struct realignment caused by a new field, not reformat churn. They aren't part of this goal and are listed only for traceability.

## 5. Findings

### QA-TIDY-01 — Re-running Tidy mid-animation can bind frames to different goals · Severity: Low · `todo` test

- **Where:** `layout.ts` §4 (frame ↔ goal matching via `isInsideFrame` on current positions) combined with `useBoardStore.tidyLayout`, which reads `activeBoardRef.current`.
- **Repro:** run the `todo` test *"…matched by geometry only (preset-style titles)"*. Frames have generic titles such as `Phase frame-03`, so the binding depends only on which frame encloses a goal's members. During the 300ms animation the store holds interpolated positions. A second Tidy click reads those, and a different frame can win the containment score. For example, in an exploratory run with untitled frames, `frame-04` was assigned to goal-01 at t = 0.25.
- **Impact:** the layout is still valid (all overlap and left-to-right checks pass at t = 0.25/0.5/0.9), but a double-click causes a visible jump and frame titles move to different goals. This doesn't happen when frames are titled after their goal (`Workstream: <goal title>`), because the +5 title score dominates. That case passes.
- **Recommended fix (Ada):** either (a) in `runResponsiveTidy`/`tidyLayout`, ignore or queue a Tidy while one is animating, or lay out from the *pre-animation* board or the previous final positions; or (b) prefer a stable binding signal such as `frame.goalId`, or remember the last binding, over geometry. Remove the `todo` option once fixed.

### Observations / recommendations

- **O-1 · Two Tidy algorithms now coexist (Medium, product).** The operator button uses the new client engine. The backend `POST /api/workspaces/{id}/tidy` and the AI `tidy_board` action (`orchestrator.AutoTidy`) still use the old algorithm, and so does offline chat-driven tidy (`simulator.ts:1493, 1854, 1914` → `autoTidyBoard`). The same board gets different layouts depending on the trigger, and an AI tidy will undo a responsive layout. *Recommendation:* point the simulator call sites at `layoutBoard`, and decide whether the backend should accept client-computed positions or port the algorithm.
- **O-2 · Unhandled rejection on persist (Low).** In `useBoardStore.tidyLayout`, `void hubApi.batchNodes(...).finally(...)` has no `.catch`. A failed save becomes an unhandled promise rejection, and the operator still sees the "auto-tidied" toast. *Recommendation:* add `.catch` with an error toast. `saveViewport` is also called on every animation frame (about 18 `localStorage` writes per Tidy); calling it once in `onComplete` is enough.
- **O-3 · Standalone pods with dependencies follow reading order, not strict left-to-right (Info).** Loose pods are sorted by dependency depth into a row-major grid. On 800px the row wraps, so `sc` lands left of `sb`, as documented by the test in `QA observations`. This is acceptable because dependent pods normally belong to a goal group, but it is worth stating in the UX spec.
- **O-4 · Large goals don't fit at the minimum zoom (Info).** Goals with 3–4 dependency columns are about 1.7k–2.1k px wide, so even at 2560px they stack in one column. Twelve of them produce a tall board where `fitViewport.zoom` clamps at 0.28 and the board doesn't fully fit. Unclaimed orchestrator frames (no goal binding) collapse to 320×220 empty boxes in the standalone region. Consider dropping empty orchestrator frames or flagging them in the UI.
- **R-4 · Tooling.** Add `"test": "node --test src/**/*.test.ts"` to `frontend/package.json` (not done here, out of scope) so CI runs these suites.

## 6. Handoff

- **Ada:** QA-TIDY-01, O-2, and optionally O-1 (simulator call sites). Remove the `todo` option in `layout.edge-cases.test.ts` once QA-TIDY-01 is fixed.
- **Operator / product:** O-1 backend parity decision.
- **Per-workspace-teams goal:** this Tidy work made no changes to team, workspace or persona files.
