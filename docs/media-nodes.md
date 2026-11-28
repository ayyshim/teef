# Media nodes

Show any file from a device's shared folders as a native canvas node. Images, SVG, video, audio, PDF and text/code render inline. Every other file gets a file card.

This generalizes [image nodes](image-nodes.md). Where the two disagree, this spec wins.

- Baseline: `main` @ `954fd9c`. Find code by symbol name; line numbers drift.
- Branch: `feat/native-media-pods`.
- Worktree: `/Users/odin/Workspace/own/teef/.worktrees/native-media-pods`. David, Ada and Maya work only there.
- Parallel goal: "Fix browser running in popup" (`fix/browser-popup`). §6.3 lists the files to leave alone.

## 0. What exists today

| Piece | Where | Keep / change |
|---|---|---|
| Orchestrator `create_image` | `applyAICreateImage`, `resolveImageRef` in `orchestrator/ai_image.go`, dispatched from `ApplyAIDecision` | Lexical checks only: absolute path, inside a shared folder at a segment boundary, image extension. At most 12 per action, dedupe on `deviceId` + `filePath`, 3-column grid, optional frame. Keep all of it except the extension filter. |
| Hub endpoint | `GET /api/devices/{id}/files/raw` → `handleDeviceImage` in `api/device_image.go` | Pulls the file in 1 MiB `READ_IMAGE_REQ` chunks. 20 MiB cap, ETag/304, `nosniff`, `CSP: sandbox`. **No Range support**, so video can't seek and Safari won't play it. |
| teefd reader | `daemon.ReadImage` in `daemon/image.go`, dispatched from `Tunnel.handleInbound` | Stateless. `Sandbox.Validate` → extension allowlist (`domain.ImageMimeByExt`) → regular file → size cap → read chunk → sniff at offset 0. |
| Frontend node | `ImageNodeView`, `lib/imageNode.ts`, `ImagePickerModal`, `addImageNode` | `<img>` of the raw URL, caption footer, lightbox, aspect-locked resize. A failed load is explained by a follow-up fetch. |
| Output renderers | `components/output/*`, `lib/output/registry.ts` | Pod outputs already use the markdown (DOMPurify), code (highlight.js, 200k-character cap), JSON and CSV renderers. Text nodes reuse them; don't change them. |

`http.DetectContentType` can't check the new types on its own. Checked with the local Go 1.27.1:

- It returns `application/octet-stream` for an MP3 without an ID3 tag, an MP4 whose brands are only `isom/iso2/avc1`, and a QuickTime `.mov`.
- It reports SVG as `text/xml`, `text/plain` or `text/html`.

§1.2 gives the rules that replace it.

## 1. Kinds

### 1.1 Allowlist

One Go table decides the kind of every path. `domain.MediaTypeForPath(path) MediaType` lives in new `backend/internal/domain/media.go` and replaces `ImageMimeByExt` and `IsImagePath`.

- It maps the lower-cased extension to `{Kind, Mime, MaxBytes}`. Unknown extensions map to `file`.
- teefd, the hub and the Orchestrator all use it.
- The frontend never derives a kind. It reads `mediaKind` from the node (§4).

| Kind | Extensions | Content-Type sent | Max size | Renders as |
|---|---|---|---|---|
| `image` | png, jpg, jpeg, gif, webp | `image/png`, `image/jpeg`, `image/gif`, `image/webp` | 20 MiB | `<img>` |
| `svg` | svg | `image/svg+xml` | 5 MiB | `<img>` only (§3.2) |
| `video` | mp4, webm, mov | `video/mp4`, `video/webm`, `video/quicktime` | 1 GiB | `<video controls>` |
| `audio` | mp3, wav, ogg, m4a | `audio/mpeg`, `audio/wav`, `audio/ogg`, `audio/mp4` | 1 GiB | `<audio controls>` |
| `pdf` | pdf | `application/pdf` | 100 MiB | `<object type="application/pdf">` |
| `text` | listed below | `text/plain; charset=utf-8` | 100 MiB served; the preview reads 256 KiB | Text preview (§1.3) |
| `file` | everything else, including no extension | `application/octet-stream`, always as `attachment` | 100 MiB | File card |

Text extensions are txt, log, diff and patch, plus every extension `lib/output/registry.ts` maps to markdown, JSON, CSV, HTML or code (svg excluded):

`md markdown mdx json csv tsv html htm xml sh bash zsh c h cc cpp cxx hpp cs css scss go ini toml java kt kts js jsx mjs cjs ts tsx mts cts php py rb rs sql swift yaml yml`

- All text is sent as `text/plain`, never `text/html` or `application/json`, so the browser never renders it as a page.
- Dotfiles such as `.env` and names without an extension (`Makefile`) are `file`. They get a card with no inline preview.
- The caps limit how much one request can stream through the device tunnel. Video and audio load by Range (§2), so a large file is never sent whole unless someone downloads it.

### 1.2 Sniff rules

On every read at offset 0, teefd checks the file's first 512 bytes against its extension. The hub always reads offset 0 first (§2.1), so every response is covered. A mismatch returns `unsupported_type` → 415.

| Extension | The content must |
|---|---|
| png, jpg/jpeg, gif, webp | Sniff (`http.DetectContentType`) as that same `image/*` type. This is today's rule. |
| svg | Sniff as `text/*`. |
| mp4, m4a | Have `ftyp` at bytes 4–8. |
| mov | Have `ftyp`, `moov`, `mdat`, `wide`, `free` or `skip` at bytes 4–8. |
| webm | Sniff as `video/webm`. |
| mp3 | Start with `ID3`, or with an MPEG frame sync: `0xFF`, then a byte whose top 3 bits are set. |
| wav | Sniff as `audio/wave`. |
| ogg | Sniff as `application/ogg`. |
| pdf | Sniff as `application/pdf`. |
| text kinds | Sniff as `text/*`, meaning no binary bytes. ANSI color codes in logs are fine. |
| file | No check. |

An empty file sniffs as `text/plain`. So it passes for `svg`, `text` and `file`, and every binary format rejects it.

### 1.3 Text preview

- **Range:** the node fetches the first 256 KiB with `Range: bytes=0-262143`.
  - `.log` files fetch the last 256 KiB instead (`Range: bytes=-262144`), because the newest lines matter most.
  - The tail preview drops its first, partial line.
- **Truncation notice:** `Content-Range: bytes a-b/<total>` gives the file size. If the total is over 256 KiB, show "Showing the first 256 KB of 3.4 MB" ("the last …" for logs).
- **Decoding:** use `new TextDecoder('utf-8')` (non-fatal). A multi-byte character cut at the edge becomes U+FFFD.
- **Renderer:** pick it with `outputKind(filePath)`.
  - markdown → `MarkdownView`
  - json → `JsonView`. It already falls back to `CodeView` when the text doesn't parse, for example when truncated.
  - csv → `CsvView`
  - html and code → `CodeView`. HTML is never rendered live; `HtmlPreview` is not used.
  - everything else → plain text
- **Loading:** lazy-load these renderers the way `components/output/index.tsx` does. They pull in marked, DOMPurify and highlight.js.

## 2. Serving API

### 2.1 `GET|HEAD /api/devices/{id}/files/raw?path=<abs path>[&download=1]`

The route, handler and URL stay the same, so existing nodes and `imageRawUrl` keep working. Go's mux already sends HEAD to a GET pattern (checked). Auth is still `requireAuth`.

1. **Validate.** `path` is required, has no NUL, and is at most 4096 bytes; otherwise 400. Unknown device → 404.
2. **Look up the type.** `want := domain.MediaTypeForPath(path)`.
3. **Probe.** Send one `READ_IMAGE_REQ` at offset 0.
   - For a GET without a Range header, read a full 1 MiB. The reader reuses those bytes, so an image still costs one round trip.
   - For HEAD or any Range request, read 1 byte, so a seek doesn't pull the file's first MiB.
4. **Check.** Device failures map to statuses as today (§2.4). Then:
   - `probe.MimeType != want.Mime` → 415 "file type does not match its extension". This catches a symlink whose target has another type, and a device that answers with a type the hub didn't expect. The hub only ever sends `want.Mime`.
   - `probe.Size > want.MaxBytes` → 413.
5. **Set the headers** in §2.3.
6. **Drop multi-range.** If the Range header contains a comma, delete it and serve the whole file. Media elements never send multi-range, and a multipart reply would re-read 1 MiB per part.
7. **Serve.** Call `http.ServeContent(w, r, "", time.Unix(0, probe.ModTime), reader)`.

`reader` is an `io.ReadSeeker` over the device:

- It knows `size` and `modTime` from the probe, and starts with the probe bytes buffered at offset 0.
- `Seek` supports start, current and end; `ServeContent` seeks to the end to learn the size.
- `Read` serves from the buffer. Otherwise it fetches `min(1 MiB, size-pos)` at `pos`.
- It returns an error when a fetch fails, returns no data, or reports a different `size` or `modTime`.
  - `ServeContent` then stops, and the body ends short of its `Content-Length`.
  - The browser sees a failed load, never a silently truncated file. This matches today's `ErrAbortHandler`.

`ServeContent` handles all Range and conditional requests. Checked with the local Go:

| Request | Response |
|---|---|
| No Range | 200, `Content-Length`, `Accept-Ranges: bytes` |
| `Range: bytes=2-5` | 206, `Content-Range: bytes 2-5/10`, `Content-Length: 4` |
| `Range: bytes=-3` | 206, `Content-Range: bytes 7-9/10` |
| `Range: bytes=20-` (past the end) | 416, `Content-Range: bytes */10`, plain-text body |
| A Range on an empty file | 200, empty body |
| `If-None-Match` equals the ETag | 304 |
| `If-Range` differs from the ETag | 200 with the whole file |
| HEAD | 200 with headers and no body. The reader is never read. |

### 2.2 Transport

The protocol doesn't change. `READ_IMAGE_REQ` sends `{path, offset, length}` and `READ_IMAGE_RES` returns `{mimeType, size, modTime, data, code, error}`. Together they already read any byte range.

- **Names stay.** `messages.go` and `tunnel.go` are not touched (§6.3). Add a comment in `daemon/image.go` saying the frame now carries every media kind.
- **teefd:** generalize `daemon.ReadImage` in place; the tunnel keeps calling it.
  - `MediaTypeForPath(canonical)` replaces the image-only lookup. An unknown extension is now `file`, not `unsupported_type`.
  - The per-kind cap replaces `MaxImageBytes`.
  - The offset-0 sniff uses §1.2.
- **Hub:** allow at most 4 chunk requests in flight per device. Use one `chan struct{}` per device ID in a package-level `sync.Map` in `device_image.go`.
  - Why: a playing video pulls chunks back to back. Each frame is about 1.4 MB and holds teefd's single write lock, so pod output frames queue behind it.
  - Take the slot before starting the 10 s per-chunk timeout.
  - Give up waiting when the request context ends.
- **Mixed versions:** a new hub with an old teefd still serves images. Every other kind fails fast with 415 "not a supported image type". Ship and restart teefd with the hub; `make build-prod` builds both.

### 2.3 Response headers

| Header | Value |
|---|---|
| `Content-Type` | `want.Mime` from the allowlist |
| `X-Content-Type-Options` | `nosniff` |
| `Content-Security-Policy` | svg: `default-src 'none'; img-src data:; style-src 'unsafe-inline'; sandbox`. Every other kind: `sandbox`, as today. |
| `Content-Disposition` | `inline`, or `attachment` for kind `file` and for `download=1`. The filename is the base name, written with `mime.FormatMediaType` so non-ASCII names survive. |
| `Cache-Control` | `private, no-cache` |
| `ETag` | `"<size>-<modTimeUnixNano>"`. It is strong, so `ServeContent` uses it for 304 and `If-Range`. |
| `Last-Modified`, `Accept-Ranges`, `Content-Length`, `Content-Range` | Set by `ServeContent` |

PDF keeps plain `sandbox`. On 2026-11-28 we verified that Chrome 158 still shows its viewer with that header. Nobody has tested a stricter `default-src` with the viewer, so don't add one.

### 2.4 Errors

Error bodies are JSON `{"error": "..."}` as today. The exception is 416, which `ServeContent` writes as plain text. HEAD responses carry the status with no body, so the frontend maps status codes to messages.

| Status | When |
|---|---|
| 400 | `path` is missing, contains NUL, or is over 4096 bytes |
| 401 | Not signed in |
| 403 | The path resolves outside the device's shared folders |
| 404 | Unknown device, or the file is missing |
| 413 | Larger than the kind's cap |
| 415 | The content fails its sniff rule, the resolved type differs from the path's type, or it isn't a regular file (directory, FIFO, device) |
| 416 | The Range starts past the end |
| 502 | The device read failed or its reply was invalid |
| 503 | The device is offline |
| 504 | No reply within 10 s. This also covers a teefd too old to know `READ_IMAGE_REQ`. |

## 3. Path security

### 3.1 Files

teefd is the authority. The hub never reads the device's disk, and serving never uses the hub's copy of `ClientDevice.Directories`.

- **Shared folders only.** Every chunk goes through `Sandbox.Validate` against teefd's live roots.
  - It runs `Abs`, `Clean` and `EvalSymlinks`.
  - The result must sit under a root at a path-segment boundary (`filepath.Rel` with no leading `..`).
  - The roots are symlink-resolved too (`SetRoots`), so `/tmp` vs `/private/tmp` works.
- **Traversal.** `..` is resolved before the check, so `/shared/../etc/hosts` becomes `/etc/hosts` → 403.
- **Symlinks.** They are fully resolved.
  - A link inside a shared folder that points outside → 403.
  - A link to another shared folder is allowed.
  - Kind and size come from the resolved file. The hub's MIME check (§2.1 step 4) rejects a link whose target has a different type from the node's path.
- **Regular files only.** `Mode().IsRegular()` is checked before opening, since reading a FIFO blocks. Directories, FIFOs and devices → 415.
- **Every chunk is re-checked.** teefd keeps no state, so a file moved out of the share mid-stream fails its next chunk. A changed `size` or `modTime` aborts the response.
- **Hub input.** The path must be non-empty, have no NUL, and be at most 4096 bytes, and the device must exist. `create_media` adds the lexical shared-folder check (§4.3); that check only fails fast and is not the security boundary.

### 3.2 Rendering

- **SVG** is only ever the `src` of an `<img>`.
  - Browsers run no script and fetch nothing external for an SVG image, so `<img>` is the sandbox.
  - Never put SVG markup in the DOM (`innerHTML`, inline `<svg>`).
  - Never load SVG through `<object>`, `<embed>` or `<iframe>`.
  - "Open in new tab" gets the strict CSP from §2.3: opaque origin, no script, no network.
- **PDF** uses `<object data type="application/pdf">` with a fallback link.
  - Isolation comes from the response's `CSP: sandbox`, which gives an opaque origin.
  - Don't put a `sandbox` attribute on the frame; nobody has tested it with Chrome's viewer.
- **Text** renders as text. Markdown goes through the existing DOMPurify-sanitized `MarkdownView`; everything else is escaped by React.
- **Video and audio** never autoplay.

## 4. Data model and Orchestrator action

### 4.1 Node `type: "media"`

The flat `domain.CanvasNode` gains one field, `MediaKind string` with JSON tag `mediaKind,omitempty`. Every other field already exists.

| Field | Notes |
|---|---|
| `type` | `"media"` |
| `mediaKind` | `image`, `svg`, `video`, `audio`, `pdf`, `text` or `file`. The hub stamps it from `filePath` on create and on load (§5). Clients never send it; the hub ignores it if they do. |
| `deviceId`, `filePath` | Required, as on image nodes |
| `title` | Optional caption. The UI falls back to the file's base name. |
| `width`, `height` | 360 × 280 by default for every kind (`domain.MediaNodeWidth/Height`, today's image size). The minimum is 160 × 120. |
| `createdBy` | `operator` or `orchestrator` |

The node has no `mimeType` or `sizeBytes`, because both go stale when the file changes. Renderers read the size from `Content-Range` or `Content-Length`.

```json
{"id": "media-1a2b3c", "type": "media", "mediaKind": "video", "deviceId": "dev-9f2c",
 "filePath": "/Users/odin/Workspace/own/teef/.teef-media/qa/flow.webm", "createdBy": "orchestrator",
 "x": 1240, "y": 60, "width": 360, "height": 280, "zIndex": 14}
```

In `types/board.ts`, `NodeType` swaps `'image'` for `'media'`, and `ImageNode` becomes:

```ts
export type MediaKind = 'image' | 'svg' | 'video' | 'audio' | 'pdf' | 'text' | 'file';

/** Reference to a file in a device's shared folder; the hub streams it on demand. */
export interface MediaNode extends BaseNode {
  type: 'media';
  /** Set by the hub. Absent only on an optimistic node the hub hasn't confirmed yet. */
  mediaKind?: MediaKind;
  deviceId: string;
  filePath: string;
  title?: string;
  createdBy?: 'operator' | 'orchestrator';
}
```

Once `'image'` leaves `NodeType`, tsc flags every leftover `=== 'image'` check (TS2367) and the `Record<NodeType, …>` size tables.

### 4.2 Operator create, update and delete

- **Create:** `POST /api/workspaces/{id}/operator-nodes`.
  - Body: `{"type":"media","x":80,"y":80,"deviceId":"…","filePath":"/abs/clip.mp4","title":"…"}`, with optional `width` and `height`.
  - The hub returns 400 unless the device is known and `filePath` is non-empty, has no NUL and is at most 4096 bytes.
  - Any extension is allowed, and the hub doesn't contact the device.
  - It returns 201 `{node, board}`; the node carries `mediaKind`. New IDs use `uid("media")`.
- **Compatibility:** `{"type":"image", …}` is still accepted. It still requires an image extension, and creates a `media` node with `mediaKind: "image"`.
- **Move, resize, caption:** `PATCH …/nodes/batch` as today. It can't change `filePath`, so `mediaKind` can't drift.
- **Delete:** `media` replaces `image` in `handleDeleteOperatorNodes` and in `isOperatorEditableType`. `clear_canvas` already removes these nodes.
- **No short ID**, so `needsShortID` is unchanged.

### 4.3 Orchestrator `create_media`

```json
{"action": "create_media", "targetIds": ["@mac>/abs/flow.webm", "/abs/report.pdf"], "targetId": "QA run 12"}
```

It behaves like today's `create_image` without the extension filter:

- **`targetIds`:** either `@<device>>/abs/path`, or a bare absolute path that falls inside exactly one device's shared folders.
  - The checks are lexical only.
  - The reply lists skipped entries.
- **Limit:** at most 12 per action. The reply notes any extras that were dropped.
- **Dedupe:** match `deviceId` + `filePath` against existing `media` nodes, migrated images included.
- **Placement with `targetId`:** use the frame with that title, matched case-insensitively, or create it.
  - Nodes go in the same 3-column grid of 360 × 280 cells with 24 px gaps.
  - The frame grows to fit.
- **Placement without `targetId`:** the grid starts to the right of all nodes at y = 60.
- **Reply:** one action ref per node, labelled with its base name.
- **Focus and toast:** focus goes to the frame, else to the first node. The toast reads "Added to canvas".

**`create_image` stays as an alias.** It uses the same handler, so existing prompts and the pinned shared-memory note keep working. Non-image files used to be skipped; now they're added. That's a superset of the old behavior.

Wiring in `brain.go` and `ai_executor.go`:

- Add `create_media` next to `create_image` in four places:
  - the `AIDecision.Action` comment
  - the prompt's action list
  - `normalizeAIAction`
  - `defaultIntentTag` (`Workspace`)
- In `ApplyAIDecision`, use `case "create_image", "create_media":`.
- Replace the prompt's `create_image` bullet with:

  > To show files from a shared folder on the canvas, use "create_media" with "targetIds" set to the files (@device>/abs/path, or an absolute path inside a shared folder; at most 12). Images, SVG, video, audio, PDF and text/code render inline; any other file shows as a file card. Set "targetId" to a frame title to place them in that frame (created if missing). "create_image" is an older name for the same action.

- In the `targetId` and `targetIds` docs, change "for create_image" to "for create_media/create_image".

## 5. Migration of existing image nodes

- **Where:** a new function `migrateImageNodesToMedia(snap *domain.WorkspaceSnapshot) int` in `backend/internal/store/migrate_media.go`.
  - Call it in `store.New` next to `migrateTeamsToAllowedWorkspaces`. Both persistence backends (file and Postgres) load through `store.New`.
  - Add its count to the existing "flush when something changed" check, and log `[store] migrated %d media nodes`.
- **What it does:**
  - Every node with `type: "image"` becomes `type: "media"`.
  - Every media node gets `mediaKind = MediaTypeForPath(filePath).Kind`. Legacy nodes all have image extensions, so they become `image`.
  - Re-stamping on every load also repairs kinds after the allowlist changes, or after an older binary dropped the field.
- **Unchanged:** `id` (old `image-…` IDs stay; IDs are opaque), position, size, z-index, `title`, `createdBy`, and edges.
- **Idempotent:** a second run changes nothing and doesn't flush.
- **Frontend:** nothing to migrate.
  - Boards live only on the hub; the browser stores only viewport and theme.
  - The UI is embedded in the hub binary, so it always matches the hub.
  - A tab left open across the upgrade needs a reload.
- **Rollback:** an older binary loads `media` nodes as an unknown type.
  - The old UI draws them as empty boxes it can't delete.
  - The old hub drops `mediaKind` on its next save.
  - Upgrading again restores them through the re-stamp. No data is lost.

## 6. Ownership

David and Ada work in the same worktree at the same time.

- Commit only your own files, as micro commits in `<type>:<message>` form.
- Before calling the branch green, verify HEAD from a clean export (`git archive HEAD | tar -x -C /tmp/x`), not from the dirty worktree.

Suggested order:

- **David:** domain table, model field, migration and the create endpoint first, so the hub returns `media` nodes. Then serving, then the Orchestrator.
- **Ada:** types and `MediaNodeView` at parity with images first, then one kind at a time.
- **Maya:** QA after both are done.

### 6.1 David owns `backend/`

| File | Change |
|---|---|
| `internal/domain/media.go` (new; replaces `image.go`) | `MediaType`, `MediaTypeForPath`, sniff rules (§1.1, §1.2), `MediaNodeWidth/Height` |
| `internal/domain/models.go` | `CanvasNode.MediaKind` |
| `internal/daemon/image.go` | Generalize `ReadImage` (§2.2) |
| `internal/api/device_image.go` | Probe, MIME and size checks, headers, device reader + `ServeContent`, per-device slots. `validateImageNode` covers media plus the image compat path. |
| `internal/api/server.go` | `handleCreateOperatorNode` and `handleDeleteOperatorNodes` only |
| `internal/orchestrator/ai_image.go` | `create_media`: drop the extension filter, create media nodes, new toast |
| `internal/orchestrator/ai_executor.go` | The one `case` line |
| `internal/orchestrator/brain.go` | Action lists, the prompt bullet, `targetId`/`targetIds` docs, `normalizeAIAction`, `defaultIntentTag` |
| `internal/store/migrate_media.go` (new), `internal/store/store.go` | §5. In `store.go`, only the call and the flush condition. |
| `API_CONTRACT.md` | Optional: document the raw endpoint. |

Tests:

- `domain/media_test.go` (new): every extension and sniff rule, including raw MP3 frames, an isom-only MP4, QuickTime, and binary data renamed to `.txt`.
- `daemon/image_test.go`.
- `api/device_image_test.go`:
  - every row of the §2.1 table
  - multi-range
  - `download=1`
  - the SVG CSP
  - a symlink whose target type differs → 415
  - a file that changes mid-stream → short body
- `api/image_node_test.go` and `api/batch_title_test.go`.
- `orchestrator/ai_image_test.go`.
- `store/migrate_media_test.go` (new).

### 6.2 Ada owns `frontend/`

| File | Change |
|---|---|
| `src/types/board.ts` | `MediaKind`, `MediaNode`, `NodeType` |
| `src/components/nodes/MediaNodeView.tsx` (new) | Chrome shared by every kind, plus one body per kind (§7). Move `ImageNodeView`'s footer, caption editing, error state and resize handle here. Keep `ImageLightbox` for image and svg. |
| `src/components/nodes/ImageNodeView.tsx` | Becomes the image/svg body, or folds into `MediaNodeView` |
| `src/lib/imageNode.ts` | Keep the path, because three hot files import it. Add `'media'` to `isOperatorEditableType`, a HEAD probe helper, and status messages for every kind. |
| `src/components/ImagePickerModal.tsx` | List every file (drop the `isImagePath` filter). Title: "Add file". |
| `src/components/ToolRail.tsx` | Button label and tooltip: "Add file" |
| `src/lib/api.ts` | `createImageNode` → `createMediaNode`, posting `type: 'media'` |
| `src/store/useBoardStore.ts` | `addImageNode` → `addMediaNode`. The resize and duplicate branches use `media`; resize keeps the aspect ratio for image, svg and video. |
| `src/components/CanvasViewport.tsx` | Render case `media` → `MediaNodeView`; keep the resize-ref wiring |
| `src/App.tsx` | Picker wiring. Add `VIDEO` and `AUDIO` to the global-shortcut ignore list, so Space or Delete on a focused player doesn't reach the canvas. |
| `src/components/MinimapControls.tsx`, `src/lib/tidy/layout.ts` | `image` → `media` (360 × 280, minimum 160 × 120) |

Tests:

- `ImageNodeView.test.ts` → `MediaNodeView.test.ts`: one render per kind, plus the skeleton shown when `mediaKind` is missing.
- `lib/imageNode.test.ts` and `lib/tidy/layout.image.test.ts`.
- `npm run lint` (tsc) is clean.

Don't modify `components/output/*` or `lib/output/*`; pod outputs depend on them. Import from them instead.

### 6.3 Parallel goal: "Fix browser running in popup"

That branch has no commits yet. It will likely touch the browser code, the pod node that hosts the browser, and maybe the shared app shell.

- **Do not touch:**
  - `backend/internal/browser/**`
  - `backend/internal/api/browser.go`
  - `backend/internal/scheduler/browser.go`
  - `backend/internal/daemon/tunnel.go`
  - `backend/internal/protocol/messages.go`
  - `frontend/src/components/browser/**`
  - `frontend/src/lib/browser/**`
  - `frontend/src/types/browser.ts`
  - `frontend/src/components/nodes/AgentNodeView.tsx`

  This is why the wire names and `ReadImage` keep their names.
- **Small hunks only:** `api/server.go`, `orchestrator/brain.go`, `store/store.go`, `App.tsx`, `CanvasViewport.tsx`, `useBoardStore.ts`, `types/board.ts`. Put new logic in new files. Don't reformat, reorder imports or move code.
- **Rename after both goals merge:** `READ_IMAGE_*`, `ReadImage`, `handleDeviceImage`, `lib/imageNode.ts`.

## 7. Frontend rendering

Every kind shares the same chrome:

- the body
- a 36 px footer with:
  - the caption (double-click to edit)
  - the device name
  - "Open in new tab" (every kind but `file`)
  - "Download" (adds `&download=1` to the raw URL)
- the bottom-right resize handle

| Kind | Body | Notes |
|---|---|---|
| no `mediaKind` | Loading skeleton | An optimistic node before the hub replies |
| `image`, `svg` | `<img loading="lazy" decoding="async" draggable={false}>` with `object-contain` | As today. Double-click opens the lightbox; resize keeps the aspect ratio. |
| `video` | `<video controls preload="metadata" playsInline>` | Aspect ratio from `videoWidth` and `videoHeight` on `loadedmetadata`. No autoplay. |
| `audio` | File icon, name, `<audio controls preload="metadata">` | |
| `pdf` | HEAD first; on 200, `<object data type="application/pdf">` with an "Open PDF" fallback link | The fallback covers browsers without a PDF viewer, such as the headless teef-browser. |
| `text` | Scrollable preview per §1.3 | Shows the truncation notice when needed |
| `file` | Icon, name, extension, size from the HEAD `Content-Length`, Download button | No preview |

- **Dragging:**
  - Image and svg bodies keep `pointer-events: none`.
  - Video, audio, PDF and text bodies take pointer events only while the node is selected, so dragging an unselected node moves it.
  - A selected node must still move when dragged by its footer, outside the buttons and caption input.
- **Errors:**
  - When an `<img>`, `<video>` or `<audio>` element fires `error`, or a probe returns a non-2xx status, HEAD the URL once and show a message for the status.
  - Generalize `describeImageFailure`:
    - 403: outside the shared folders
    - 404: file missing
    - 413: too large for its type
    - 415: content doesn't match the extension
    - 503: device offline
    - 504: device didn't respond
  - If the HEAD returns 200 after a media error, the browser can't decode the file. Show "Can't play this file here. Download it instead."
  - Keep the Retry button.

## 8. QA checklist (Maya)

Use an isolated hub and teefd only. Never use the Operator's `~/.teef` or port 8080. Set `TEEF_BROWSER=off` on the QA teefd so it doesn't start a second managed Chromium. Put flags before positional arguments.

```sh
cd /Users/odin/Workspace/own/teef/.worktrees/native-media-pods/backend
go run ./cmd/teef start --foreground --no-sidecar --no-auth --addr :18080 \
  --state-file /tmp/teef-media/state.json --pid-file /tmp/teef-media/teef.pid
# Get a pairing code from POST /api/devices/pair-token on :18080, then:
go run ./cmd/teefd pair --config /tmp/teef-media/device.json --hub http://127.0.0.1:18080 --token <code> --name qa --no-start
go run ./cmd/teefd share --config /tmp/teef-media/device.json /tmp/teef-media/share
TEEF_BROWSER=off go run ./cmd/teefd start --config /tmp/teef-media/device.json --foreground
```

Fixtures, created in `/tmp/teef-media/share`:

```sh
ffmpeg -f lavfi -i testsrc=duration=5:size=640x360:rate=30 -c:v libvpx-vp9 clip.webm
ffmpeg -f lavfi -i testsrc=duration=5:size=640x360:rate=30 -pix_fmt yuv420p clip.mp4
ffmpeg -f lavfi -i testsrc=duration=60:size=1920x1080:rate=30 -pix_fmt yuv420p -preset ultrafast -b:v 5M long.mp4  # ~37 MB
say -o tone.aiff hello && afconvert -f WAVE -d LEI16 tone.aiff tone.wav && afconvert -f m4af -d aac tone.aiff tone.m4a
ffmpeg -i tone.wav tone.mp3 && ffmpeg -i tone.wav -id3v2_version 0 raw.mp3 && ffmpeg -i tone.wav -c:a libvorbis tone.ogg
mkfile -n 1100m big.mp4                                     # 413 without real content
mkfifo pipe.mp4; mkdir dir.png; printf 'not a png' > fake.png
ln -s /etc/hosts escape.txt; ln -s clip.webm alias.mp4      # 403, and 415 (type differs)
```

Add a PDF, a markdown file, a JSON file, a 1 MB+ `.log`, an `.html` file and an unknown type such as `.zip`.

Endpoint checks (`curl -s -D - -o /dev/null …`):

- Every kind returns 200 with the §2.3 headers. svg has the strict CSP; text is `text/plain`.
- Every row of the §2.1 Range table, plus multi-range (`bytes=0-1,5-6`), which returns 200.
- `download=1` → `attachment`. The `.zip` is always `attachment`.
- `raw.mp3` → 200.
- `fake.png`, `dir.png`, `pipe.mp4` and `alias.mp4` → 415. The FIFO request must return, not hang.
- `escape.txt` and `../` traversal → 403.
- A missing file → 404.
- `big.mp4` → 413.
- With teefd stopped → 503.
- Seeking a 30 MB+ video returns 206s, the device stays online, and a running pod keeps streaming output.

UI checks in the teef-browser. Save screenshots to `.teef-media/native-media-pods/`.

- **Adding nodes:** one node per kind, both from the picker and from `create_media`:
  - mixed kinds
  - 13 paths → 12 added
  - a frame title
  - a duplicate
- **Alias:** `create_image` with an mp4 adds it.
- **Playback:**
  - The webm plays and seeks: with `eval`, set `currentTime` and check that `seeked` fires.
  - Audio plays.
  - The mp4 either plays or shows the "Can't play" fallback. headless-shell may not have H.264.
- **PDF:** headless-shell has no PDF viewer, so expect the fallback link there. Inline rendering needs a check in desktop Chrome by the Operator. Report it as a harness limitation; don't launch another browser.
- **Text:**
  - markdown renders
  - the `.log` shows its tail with the notice
  - JSON is pretty-printed
  - HTML shows as code
- **Interaction:** for each kind, check drag, select, resize, delete, and the error state with teefd stopped. Space on a focused video must not trigger canvas shortcuts.
- **Migration:**
  1. Stop the hub.
  2. In `state.json`, change one media node to `"type":"image"` and remove its `mediaKind`.
  3. Start the hub. The node is back to `media`/`image`, the log line prints, and the state file is rewritten.
  4. Restart again. No log line this time.

## Rejected alternatives

- **A new `READ_MEDIA_REQ` frame.** An old teefd would time out on it (504 after 10 s) instead of still serving images. It would also touch `messages.go` and `tunnel.go`, which the popup goal shares.
- **One node type per kind** (`video`, `audio`, …). Seven types to wire into every delete guard, size table, minimap check and migration, instead of one type plus a field.
- **The frontend derives the kind from the extension.** That's a second allowlist to keep in sync with Go. The hub-stamped `mediaKind` is the single source.
- **Storing `mimeType` and `sizeBytes` on the node.** Both go stale as soon as the file changes.
- **Hand-written Range parsing.** `ServeContent` already handles ranges, 416, `If-Range`, 304 and HEAD correctly.
- **Opening files through `os.Root`** to close the race between the symlink check and the open.
  - The race only lets someone who can write to the share show the Operator another of the Operator's own files.
  - Every other device file path uses `Sandbox.Validate`, and `os.Root` would diverge from it.
- **`Cross-Origin-Resource-Policy: same-origin`.** The SameSite=Lax session cookie already keeps other sites from loading these authenticated URLs. Nobody has tested the header with Chrome's PDF viewer, which may fetch byte ranges itself.
- **Rendering SVG inline or in an iframe.** `<img>` is the only context with no script and no network by default.

## Out of scope

- Short IDs and @-mentions for media nodes.
- Thumbnails and video posters.
- HEIC, AVIF, FLAC and other formats. They get file cards.
- Windows paths in `create_media`; the lexical check assumes POSIX paths.
- Pipelined chunk reads.
- Letting pod frames jump ahead of media frames in teefd's writer.
- Listing media nodes in the Orchestrator's canvas summary.
