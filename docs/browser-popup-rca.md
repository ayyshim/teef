# RCA: the managed browser breaks in a popup

- Baseline: `main@954fd9c`. Branch `fix/browser-popup`, worktree `/Users/odin/Workspace/own/teef/.worktrees/browser-popup`.
- Line numbers are from that commit. If they drift, find the code by symbol name.
- Both failures below were reproduced with teef-browser on 2026-11-28. Screenshots are listed at the end.

## Summary

Two separate faults share the "browser in a popup" symptom.

| # | What the Operator sees | Layer | Owner |
|---|---|---|---|
| A | Clicking ⤢ (Expand browser view) on a pod makes the live view vanish. The "popup" is a 43×43 px scrap at the canvas origin, under the tool rail. It can't be closed without reloading the page. | frontend | Ada |
| B | A page opens a popup window or new tab (`window.open`, `target=_blank`, "Sign in with…"). The agent, the live view and takeover input all stay on the first tab, so the popup can't be seen or reached. | backend | David |

A almost certainly matches the report, since the expanded view is the only popup the UI has, and it's the smaller fix. B is the same class of problem one level down. It blocks the login and SSO flows that `request_help` exists for.

## A. The expanded live view renders inside the canvas

### Repro

1. Open any workspace with a pod that has a browser session. To get one without an agent, use the isolated hub recipe at the end.
2. Click **Expand browser view** (⤢) in the pod's browser pane.

What happens, measured in Chrome 158 at 1440×900:

| | zoom 90% | zoom 100% |
|---|---|---|
| dialog (`position: fixed; inset: 0`) | 43×43 px at (0,56) | 48×48 px at (0,56) |
| live-view surface | 2×2 px | 2×2 px |
| frame `<img>` | 0×0 px | 0×0 px |
| containing block | world layer, `matrix(0.9,0,0,0.9,0,0)`, 0×0 | world layer, `translate(0px, 0px)`, 0×0 |

On top of that:

- The inline view is gone from the node (`expanded ? null : view(...)`), so no live view is left anywhere.
- The ✕ button sits at (7,25). That's outside the canvas's `overflow-hidden` box and under the TopBar logo. A real click hits the logo, and the dialog stays open.
- Focus falls to `<body>` because the ⤢ button unmounts. The dialog's `onKeyDown` therefore never sees Escape. Escape does nothing.
- The only way out is reloading the page.

### Root cause

`BrowserPane` renders the dialog inline, deep inside the canvas:

- `frontend/src/components/browser/BrowserPane.tsx:54-74`. The dialog is `fixed inset-0 z-[60]`. Its parent chain is AgentNodeView, then the node wrapper, then the world layer.
- `frontend/src/components/CanvasViewport.tsx:704-707,806-812`. The world layer always has a `transform`: `translate(...)` at zoom 1, `translate(...) scale(...)` otherwise.

Under the CSS transforms spec, any `transform` other than `none`, including `translate(0px, 0px)`, makes that element the containing block for `position: fixed` descendants. So `inset: 0` resolves against the world layer. That layer is a 0×0 box at world (0,0), scaled by zoom, and inside the canvas's `overflow-hidden isolate` container (`CanvasViewport.tsx:727`). The dialog's `z-[60]` only competes inside that stacking context, which is why the tool rail and the context strip cover it.

**Hypothesis check.** In the broken state, I moved the same dialog DOM node to `document.body`, which is what `createPortal` does. Results:

- The dialog became 1440×900.
- The live view became 988×617.
- The ✕ button became topmost.
- `z-60` covered the TopBar and the right panel, because it's above every other layer on the page (the other modals use `z-50`).

See screenshot 04.

The canvas already has this pattern: `ImageLightbox` portals to `document.body` (`frontend/src/components/nodes/ImageNodeView.tsx:237-300`). The browser dialog was never given the same treatment.

### Fix spec (Ada, `frontend/`)

All changes are in `frontend/src/components/browser/BrowserPane.tsx` unless noted.

1. **Portal the dialog**: wrap the existing dialog JSX in `createPortal(…, document.body)`. This is the root fix. Keep the inline view unmounted while expanded, as it is today.
2. **Stop pointer bubbling at the dialog root**: `onPointerDown={(e) => e.stopPropagation()}`.
   - Portal events still bubble through the React tree. Without this, a press anywhere in the dialog reaches the node wrapper's `handleNodePointerDown` (`CanvasViewport.tsx:481,1057`). That selects the pod, and moving the mouse then drags it on the canvas behind the dialog.
   - `ImageLightbox` guards against the same thing (`ImageNodeView.tsx:268`).
   - The canvas wheel listener is a native listener on the canvas DOM node, so a portaled dialog is already outside it.
3. **Keep the keyboard in the dialog.**
   - Focus the ✕ button when the dialog opens: a ref plus an effect, as in `ImageLightbox`.
   - Give the dialog root `tabIndex={-1}`. Clicks on the backdrop or panel then keep focus inside the dialog.
   - Use `onKeyDown={(e) => { e.stopPropagation(); if (e.key === 'Escape') setExpanded(false); }}`.
   - This stops the global shortcuts while the dialog is open. Those are `App.tsx:228-299` (`v h n f m o 0`, Cmd+Z undo, and Backspace/Delete, which deletes selected stickies, frames and memories) and Space-to-pan (`CanvasViewport.tsx:189-214`). React stops the native event at its listener on the portal container, `body`, so these `window` bubble listeners never run.
   - **Do not** copy `ImageLightbox`'s capture-phase `window` key listener (`ImageNodeView.tsx:256`). It stops keys before they reach the remote-browser surface, which would break typing during takeover.
   - With the bubble approach, while the Operator controls the surface, Escape goes to the remote page because the surface already stops propagation. They close with ✕, which matches how remote-desktop viewers behave.
4. **Fit short windows.** Add `max-h-full overflow-y-auto` to the inner panel. At 1280×720 the panel measured 721 px tall (top at y=-1). Any shorter window clips the header and the ✕ button.
5. **Size the surface from the frame.** This is needed for Part B and also fixes a bug that exists today.
   - In `frontend/src/components/browser/BrowserView.tsx:49`, use `const viewport = { width: frame?.width || session.viewportWidth, height: frame?.height || session.viewportHeight };`.
   - Why: the hub sends `viewportWidth/Height` only with state changes. `web()` in `backend/internal/scheduler/browser.go:78-98` copies the latest frame size at broadcast time. So after the agent's `viewport` tool, or a switch to a 480×600 popup (Part B), the size stays stale. The aspect ratio and `toViewportPoint` mapping are then wrong, and clicks land in the wrong place.
   - Each frame carries the device size of the image on screen (`WebBrowserFrame.Width/Height`, taken from CDP `ScreencastFrameMetadata.DeviceWidth/Height`). That's the coordinate space `Input.dispatchMouseEvent` expects.

Tests:

- **Unit test** in `BrowserView.test.ts` (SSR, `node --import jiti/register --test …`):
  - A frame of 480×600 with a 1280×800 session renders `aspect-ratio:480 / 600`.
  - A frame with no size falls back to the session size.
- **No unit test for the portal.** These tests are SSR `renderToStaticMarkup`, which can't render portals and has no layout. jsdom wouldn't compute layout either. Don't add a DOM test dependency for this. Maya's browser QA is the regression lock; see the checklist below.
- Run `npm run lint` (`tsc --noEmit`) and `npm run build`.

## B. Popups and new tabs opened by the page are invisible and unreachable

### Repro

These steps use the agent's own managed browser with teef-browser. The test pages are in the recipe at the end.

1. `navigate http://127.0.0.1:18091/index.html`, then `click #open`. The page calls `window.open('/popup.html', 'signin', 'width=480,height=600')`.
   - `read #status` returns `popup opened: yes`.
   - The popup is live and visible. Through the opener's same-origin handle it reports title `Popup sign-in`, `visibilityState: "visible"`, and that `#ok` exists.
2. Every tool still reports `Current page: Popup opener (…/index.html)`. The screenshot shows only tab 1 (screenshot 01).
3. `click #ok`, the popup's button, waits the full 30 s op timeout and fails with `context deadline exceeded`.
4. `click #blank`, a `target=_blank` link, opens a second tab. The agent still stays on the opener.

The same holds for the Operator, because the screencast and takeover input use the same single tab. After `request_help`, they see the opener only. Their clicks and keys go to the opener, so they can't finish a "Sign in with Google" popup either.

### Root cause

- `backend/internal/browser/driver.go:105-107`. `NewChromeDriver` creates one tab context (`chromedp.NewContext(allocCtx)`). The driver never attaches to any other target.
- Every operation runs on that one `d.tabCtx`:
  - `opContext` (`driver.go:136-140`), used by navigate, click, type, read, eval, screenshot and viewport
  - `Input` (`driver.go:254-293`), which carries the Operator's takeover input
  - `StartScreencast` (`driver.go:295-336`), which produces the live view
  - `Page` (`driver.go:193-200`), which supplies the status URL and title
- Popups always open. chromedp's default allocator flags include `--disable-popup-blocking` (`chromedp@v0.24.0/allocate.go:108`; the live process shows the flag too). So every `window.open` or `target=_blank` creates a new page target that nothing follows.
- Popup tabs are also never closed before the session ends.

### Fix spec (David, `backend/`)

The behavior to build: **follow the newest tab, like a normal browser does.** When a page opens a popup or tab, the agent tools, live view and takeover input move to it. When it closes, they move back to the previous live tab. There is no protocol change and no new tool.

1. **Track tabs** in `chromeDriver`.
   - Keep `tabCtx` as the root tab and add a small mutex-guarded stack of tabs, root first. The newest live tab is the active one.
   - `opContext` and `Input` derive from the active tab's context. Read it once at the start of each operation.
2. **Adopt new tabs with one loop for the whole browser.**
   - Loop on `chromedp.WaitNewTarget(d.tabCtx, func(i *target.Info) bool { return i.Type == "page" })`. It is one-shot, so re-arm it after each match. Exit on `tabCtx.Done()`; the channel doesn't close when the context ends.
   - Keep a set of adopted target IDs and skip repeats. Every attached page session turns on `Target.setDiscoverTargets` (`chromedp@v0.24.0/chromedp.go:624`). `WaitNewTarget` matches any unattached target that has an `OpenerID`, so loops on several tabs would adopt the same popup twice.
   - Attach with `chromedp.NewContext(d.tabCtx, chromedp.WithTargetID(id))` plus one `chromedp.Run`. chromedp's `ExampleWaitNewTarget` shows the pattern.
   - Use the **root** context as the parent. Cancelling a chromedp tab context closes its target, so a child of a popup's context would be closed along with that popup.
   - Bound the attach the way `NewChromeDriver` bounds its start (`context.AfterFunc` cancels on overrun), not with a timeout context.
   - Push the new tab and make it active.
   - The e2e test must show that a popup opened *by a popup* is adopted. If the root's loop doesn't see it, arm the same deduped loop on each adopted tab as well.
3. **Handle closes.**
   - After attaching, wait on `chromedp.Detached(popCtx)` or `popCtx.Done()`.
   - Remove that tab from wherever it is in the stack, since a middle tab can close too, and cancel its context.
   - If it was the active tab, the previous live tab becomes active.
4. **Move the screencast with the active tab.**
   - Store `onFrame` in the driver.
   - On each switch, under `castMu`: cancel the old cast context (best-effort `page.StopScreencast` if that tab is still alive), then start a cast on the new active tab with the same `onFrame`.
   - `StopScreencast` stops whichever tab is casting.
5. **Tell the session when the active tab changes**, so it emits the new URL and title. The Operator needs to see which site they're typing a password into.
   - For example, extend the interface to `StartScreencast(onFrame, onTabChange func())`. `session.ensureDriver` (`session.go:166`) then passes `func() { s.refreshPage(context.Background(), d) }`.
   - Call it from the adopt or close goroutine, never from a chromedp listener; listeners must not run commands.
   - Update `stubDriver` (`session_test.go:78`) and the call in `driver_e2e_test.go:103`.
6. **Tie liveness to the root tab only.** This is critical.
   - `Alive()` and `classify()` (`driver.go:126,144-157`) must keep checking the root `tabCtx`, never a popup's context.
   - A popup that closes during an operation (for example, the agent clicks Approve and the page calls `window.close()`) must not mark the browser dead. Otherwise `ensureDriver` restarts Chromium, and `Close()` deletes the profile dir (`driver.go:132`), which wipes the cookies the login just set.
   - If the operation's tab detached during the operation, return nil or a plain "the popup closed" message. `refreshPage` will then report the opener.
7. **Agent hint.** Add one line to `mcpInstructions` (`mcp.go`): "When a page opens a popup or new tab, your tools and the live view switch to it; when it closes you are back on the previous page."

Edge cases to cover:

- A second popup from the opener while one is open (newest wins).
- A popup that opens another popup.
- A popup opened during takeover. This is the SSO case: the Operator must see and control it.
- `about:blank` popups that navigate afterwards.
- Stale frames from the old tab after a switch (cancelling the cast drops them).
- All tabs end with `Close()`, because the allocator cancel kills the browser.

Tests:

- **`driver_e2e_test.go`** (real Chromium, `TEEF_BROWSER_E2E=1`). Use a page with a `window.open` button and a `target=_blank` link, and assert:
  - after each click, `Page()` is the popup and `Click("#ok")` in it succeeds;
  - a screencast frame arrives after the switch;
  - after the popup calls `window.close()`, `Page()` is the opener again and `Alive()` is still true;
  - in the `window.open` case, the opener received the popup's `postMessage`. A `target=_blank` tab has no `opener`.
  - Also verify that a `target=_blank` tab (implicit `noopener`) reports an `OpenerID`. `WaitNewTarget` skips targets without one.
- **`session_test.go`** (stub driver): a tab-change callback makes the session emit `BROWSER_STATE` with the new URL.
- Run `go vet ./...` and `go test ./...` from `backend/`.

## QA checklist (Maya)

Use the isolated hub recipe below, with teef-browser at 1440×900, 1280×720 and dark mode. The fixed state is screenshot 04.

**Part A**, after clicking ⤢:

- [ ] `dialog.parentElement === document.body`, and the dialog rect equals the viewport.
- [ ] At 1440×900 the surface is at least 900 px wide.
- [ ] At zoom 90% and 100%, `document.elementFromPoint` at the ✕ center hits ✕. A real click closes the dialog.
- [ ] Escape closes it. On open, focus is on ✕.
- [ ] A press-and-drag inside the dialog doesn't select or move the pod behind it.
- [ ] Pressing `h`, `n`, `0` or Backspace (with a sticky selected) changes no tool, view or node.
- [ ] At 1280×720 the panel fits or scrolls, and ✕ stays reachable.
- [ ] Take over inside the expanded view, then click the image center. The fake device's `input.log` shows about `x=640, y=400`. Key presses arrive as `keyDown`/`keyUp` events.

**Part B** can only be checked in the Operator's own teef-browser after the build pod installs the new `bin/teefd`. Until then, David's e2e test is the check.

- [ ] `click #open` gives `Current page: Popup sign-in`.
- [ ] `type #code` and `click #ok` work.
- [ ] The tools report the opener again, and `#status` reads `popup said: signed-in:<code>`.
- [ ] `click #blank` follows the new tab.

## Rejected alternatives

- **Special-casing zoom 1.** Fails: `translate(0px, 0px)` alone still traps fixed descendants (measured at 100%).
- **Removing `transform` from the world layer, or lifting the dialog state up to `App`.** Both are much larger changes to canvas pan/zoom or state flow. The portal does the same job in a few lines and matches `ImageLightbox`.
- **Forcing popups into the same tab** (overriding `window.open`, rewriting `target=_blank`). Breaks OAuth popups that `postMessage` the opener and close themselves.
- **Re-enabling popup blocking.** Same SSO breakage.
- **Tab list/switch/close MCP tools and a tab strip in the UI.** More surface than this bug needs. It's a follow-up if agents need to return to an opener without closing the popup. Until then they can `eval window.close()` on script-opened popups.
- **Hub re-broadcasting the session when the frame size changes.** Not needed once A5 sizes the surface from the frame.

## Out of scope (noted)

- `click` on a selector that never appears waits the full 30 s and returns a bare `context deadline exceeded`. A clearer "no visible element matches …" error would help agents.

## Isolated repro recipe

This doesn't touch the Operator's hub (`:8080`, `~/.teef`) or teefd. It uses `bin/teef` at `954fd9c`, or any newer build.

```sh
R=/private/tmp/popup-repro; mkdir -p $R/hub/home $R/www $R/scripts
# 1. hub: own HOME, state, pid, log and port; no auth, no Docker
cd $R/hub && HOME=$R/hub/home /Users/odin/Workspace/own/teef/bin/teef start --foreground \
  --addr 127.0.0.1:18090 --public-url http://127.0.0.1:18090 --state-file $R/hub/hub-state.json \
  --pid-file $R/hub/teef.pid --log-file $R/hub/teef.log --no-sidecar --no-auth &
# 2. stop it once (kill $(cat $R/hub/teef.pid)), add an agent node to the board, start it again (step 1)
python3 -I - <<'EOF'
import json; p='/private/tmp/popup-repro/hub/hub-state.json'; d=json.load(open(p)); b=d['snapshot']['boards'][0]
b['nodes'].append({'id':'agent-popup-repro','type':'agent','x':140,'y':110,'width':340,'height':320,'zIndex':5,
  'title':'Repro: browser live view in popup','status':'running','persona':'Maya','roleLabel':'QA Engineer','cliRuntime':'Claude Code'})
json.dump(d, open(p,'w')); print(b['id'])
EOF
# 3. pair a fake device and stream a session. Save the script below as $R/scripts/fake-device.mjs.
#    Any 1280x800 JPEG works as the frame, e.g. sips -s format jpeg <some.png> --out $R/frame.jpg
H=http://127.0.0.1:18090; CODE=$(curl -s -X POST $H/api/devices/pair-token | python3 -I -c "import sys,json;print(json.load(sys.stdin)['code'])")
TOKEN=$(curl -s -X POST $H/api/devices/pair -H 'Content-Type: application/json' \
  -d "{\"token\":\"$CODE\",\"name\":\"repro-mac\",\"hostname\":\"repro-mac.local\",\"os\":\"macOS\",\"installedClis\":[\"Claude Code\"],\"directories\":[]}" \
  | python3 -I -c "import sys,json;print(json.load(sys.stdin)['deviceToken'])")
node $R/scripts/fake-device.mjs $H "$TOKEN" <boardId> agent-popup-repro $R/frame.jpg $R/hub/input.log &
# 4. teef-browser: navigate http://127.0.0.1:18090/ and finish the setup wizard with dummy values
```

<details><summary><code>fake-device.mjs</code> (Node 22+; answers takeover/hand-back and logs operator input)</summary>

```js
import { readFileSync, appendFileSync } from 'node:fs';
const [hub, token, wsId, podId, framePath, inputLog] = process.argv.slice(2);
const data = readFileSync(framePath).toString('base64');
let state = 'agent';
const ws = new WebSocket(hub.replace(/^http/, 'ws') + '/ws/device?token=' + encodeURIComponent(token));
const env = (type, payload, requestId) => JSON.stringify({ type, requestId, workspaceId: wsId, nodeId: podId, timestamp: new Date().toISOString(), payload });
const status = () => ({ sessionId: podId, workspaceId: wsId, nodeId: podId, state, url: 'http://127.0.0.1:18091/index.html', title: 'Popup opener', watching: true, updatedAt: new Date().toISOString() });
ws.onopen = () => {
  ws.send(env('BROWSER_STATE', status()));
  let seq = 0;
  setInterval(() => ws.send(env('BROWSER_FRAME', { sessionId: podId, data, width: 1280, height: 800, seq: ++seq })), 1000);
  setInterval(() => ws.send(env('PING', null)), 10000);
};
ws.onmessage = (ev) => {
  const f = JSON.parse(ev.data);
  if (f.type === 'BROWSER_CONTROL') {
    if (f.payload?.action === 'takeover') state = 'operator';
    if (f.payload?.action === 'handback') state = 'agent';
    ws.send(env('BROWSER_CONTROL_RES', { status: status() }, f.requestId));
    ws.send(env('BROWSER_STATE', status()));
  } else if (f.type === 'BROWSER_INPUT') appendFileSync(inputLog, JSON.stringify(f.payload) + '\n');
};
ws.onclose = () => process.exit(1);
```
</details>

<details><summary>Popup test pages for Part B (serve with <code>python3 -I -m http.server 18091 --bind 127.0.0.1 --directory $R/www</code>)</summary>

`index.html`:

```html
<!doctype html><html><head><title>Popup opener</title></head>
<body><h1>Opener page (tab 1)</h1>
<p id="status">waiting</p>
<a id="blank" href="/popup.html" target="_blank">Open popup via target=_blank link</a>
<button id="open" onclick="window.__w = window.open('/popup.html','signin','width=480,height=600'); document.getElementById('status').textContent = 'popup opened: ' + (window.__w ? 'yes' : 'blocked')">Sign in with popup (window.open)</button>
<script>window.addEventListener('message', function (e) { document.getElementById('status').textContent = 'popup said: ' + e.data; });</script>
</body></html>
```

`popup.html`:

```html
<!doctype html><html><head><title>Popup sign-in</title></head>
<body><h1>Popup sign-in page (tab 2)</h1>
<input id="code" placeholder="code"><button id="ok" onclick="if (window.opener) window.opener.postMessage('signed-in:' + document.getElementById('code').value, '*'); window.close()">Approve</button>
</body></html>
```
</details>

## Screenshots

These are in `/Users/odin/Workspace/own/teef/.teef-media/browser-popup-rca/`:

- `01-agent-after-window-open.png`: the agent's view after `window.open`. Only the opener is visible.
- `02-canvas-inline-live-view.png`: the pod with its inline live view, before expanding.
- `03-expand-popup-at-zoom-90.png`: after ⤢. The inline view is gone and the dialog is a scrap at the top-left.
- `04-hypothesis-dialog-moved-to-body.png`: the same dialog node moved to `<body>`, which is the fix.
- `05-expand-popup-at-zoom-100.png`: still broken at zoom 100% (`translate(0px, 0px)`).
- `06-broken-dialog-closeup-2x.png`: close-up of the broken dialog.
