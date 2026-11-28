# Image nodes

Show image files from a device's shared folders as nodes on the canvas.
For example, an agent's screenshot.

- Baseline: `main` @ `246d698`. Find code by symbol name; line numbers drift.
- Branch: `feat/canvas-image-nodes`.
- Worktree: `/Users/odin/Workspace/own/teef/.worktrees/canvas-image-nodes`.

Uploaded attachments already render as images (`AttachmentNodeView`), but they are copies kept in hub storage.
An image node stores only a reference (device + path). The hub streams the current file from the device on demand.

## 1. Node `type: "image"`

The node uses the flat `domain.CanvasNode` and the TS `CanvasNode` union. It reuses existing fields, so the Go struct gets no new fields.

| Field | Notes |
|---|---|
| `deviceId` | Required. `ClientDevice.id`. |
| `filePath` | Required. Absolute path on that device. Same field name as diff and attachment nodes. |
| `title` | Optional caption. The UI falls back to the file's base name. Same field name as attachment nodes. |
| `width`, `height` | Box size, like every node. Optional on create; the default is 360 × 280. |
| `createdBy` | `operator` or `orchestrator`. |

The requested names `path` and `caption` became `filePath` and `title` to match existing code.

- **Create (Operator):** `POST /api/workspaces/{id}/operator-nodes` with the image fields.
  - Example body: `{"type":"image","x":80,"y":80,"deviceId":"…","filePath":"/abs/shot.png","title":"…"}`.
  - The hub returns 400 unless the device is known, `filePath` is non-empty, and the extension is allowlisted.
  - The hub does not contact the device on create.
  - `zIndex` is the board's current max + 1.
- **Move, resize, caption:** the existing `PATCH …/nodes/batch` already handles any node type.
- **Delete:** add `image` to the sticky/frame/memory allowlist in `handleDeleteOperatorNodes` and in the frontend delete guards. `clear_canvas` already removes image nodes.
- **No short ID in v1** (`needsShortID` is unchanged), so image nodes can't be @-mentioned.

## 2. `GET /api/devices/{id}/files/raw?path=<abs path>`

This route sits next to `GET /api/devices/{id}/files` and uses the same `{id}` naming. The frontend uses this URL directly as an `<img src>`:

`/api/devices/${encodeURIComponent(deviceId)}/files/raw?path=${encodeURIComponent(filePath)}`

The session cookie authenticates it, and in dev Vite proxies `/api`.

Rules:

- **Auth:** `requireAuth` (Operator session or Bearer token).
- **Location:** teefd resolves the path with `Sandbox.Validate` (`Abs`, clean, `EvalSymlinks`). It must land inside one of that device's shared folders.
  - teefd's live config is the authority. The hub's `ClientDevice.Directories` copy is never used for this check.
- **Type:** the extension of the **resolved** path must be `.png`, `.jpg`, `.jpeg`, `.gif` or `.webp` (case-insensitive).
  - The first bytes must also sniff (`http.DetectContentType`) as the same type.
  - SVG is never served.
- **Regular files only:** check `Mode().IsRegular()` before opening, because reading a FIFO blocks.
- **Size:** at most 20 MiB (`20 << 20`), checked on stat and again while streaming.

A successful response is `200` with the file bytes and these headers:

- `Content-Type`: `image/png`, `image/jpeg`, `image/gif` or `image/webp`, taken from the allowlist.
- `Content-Length`.
- `X-Content-Type-Options: nosniff`.
- `Content-Security-Policy: sandbox` and `Content-Disposition: inline; filename="<base>"`, as in `handleDownloadAttachment`.
- `Cache-Control: private, no-cache` and `ETag: "<size>-<modTimeUnixNano>"`. A matching `If-None-Match` returns `304`.

Errors use the usual `{"error": "<message>"}` body:

| Status | When |
|---|---|
| 400 | `path` is missing, contains NUL, or is longer than 4096 bytes |
| 401 | Not signed in (`requireAuth`) |
| 403 | Resolves outside the device's shared folders |
| 404 | Unknown device, or the file is missing |
| 413 | Larger than 20 MiB |
| 415 | Not a PNG/JPEG/GIF/WebP by extension or by content, or not a regular file |
| 502 | The device's read failed or its reply was invalid |
| 503 | Device offline |
| 504 | No reply from the device within 10 s. This also covers a teefd too old to know `READ_IMAGE_REQ`. |

If a failure happens mid-stream, the response is aborted and the browser shows a broken image. Causes:

- The file's size or mtime changed between chunks.
- The device dropped.

### Hub ↔ teefd transport

The hub reads at most 8 MiB per device frame (`ServeDeviceWS`: `SetReadLimit(8 << 20)`). teefd writes each frame with a 10 s deadline (`Tunnel.sendFrame`). A 20 MB image in one frame would be about 27 MB of base64. That breaks the read limit, which drops the device socket and every running pod's stream with it.

Instead, the hub pulls the file in chunks through `Hub.RequestDevice`:

- `READ_IMAGE_REQ` `{path, offset, length}`. teefd caps `length` at 1 MiB.
- `READ_IMAGE_RES` `{mimeType, size, modTime, data, code, error}`.
  - `data` is `[]byte` (base64 in JSON).
  - `code` is one of `forbidden`, `not_found`, `unsupported_type`, `too_large`, `read_failed`. The hub maps it to the statuses above.

How each side handles chunks:

- **teefd:** new `daemon.ReadImage(sb, req)`, dispatched from `Tunnel.handleInbound` like `READ_FILE_REQ`. It is stateless and re-checks every rule on each chunk. It sniffs content when `offset == 0`.
- **Hub:** it sends headers after the first chunk, then loops until `size` bytes are written. It aborts if `size` or `modTime` change, or if it would pass 20 MiB.

Rejected alternatives:

- **Raise the frame limit to about 32 MiB.** Each image would hold teefd's write lock for the whole transfer and hit the 10 s write deadline on slow links. The hub would also buffer about twice the file.
- **Copy the file into attachments.** The copy goes stale and duplicates storage. The Operator asked for serving from shared folders.

## 3. Orchestrator action `create_image`

`{"action": "create_image", "targetIds": [<files>], "targetId": "<optional frame title>"}`

Wire it into:

- `AIDecision`
- `normalizeAIAction`
- `defaultIntentTag` (`Workspace`)
- the system prompt's action list and its `targetId`/`targetIds` docs
- `ApplyAIDecision`

Rules:

- **`targetIds` entries** use either form:
  - `@<device>>/abs/path`, the existing device-path mention syntax (`reDevicePathMention`, `matchDeviceByHandle`).
  - A bare absolute path. It resolves to the one device whose shared folder contains it. If zero or several devices match, the path is skipped.
- **Lexical checks, no I/O.** Each path must:
  - have an allowlisted extension;
  - sit inside one of its device's shared folders (`ClientDevice.Directories`), matching at a path-segment boundary.

  The reply lists skipped paths. teefd still enforces the real rules when the image is served.
- **Limit:** at most 12 images per action. The reply notes any extras that were dropped.
- **Dedupe:** if a node with the same `deviceId` + `filePath` is already on the board, the action references that node instead of adding a new one.
- **`targetId` set:** use the frame with that title (case-insensitive). If there is none, create it the way `create_frame` does.
  - New images go below the frame's existing children in a 3-column grid of 360 × 280 cells with 24 px gaps.
  - The frame grows to fit.
- **No `targetId`:** the same grid starts to the right of all nodes at y = 60, as `create_frame` does.
- **Result:**
  - Nodes get `createdBy: "orchestrator"` and an empty `title`.
  - The reply's `actions` hold one ref per image, labelled with its base name.
  - Focus goes to the frame, or to the first image if there is no frame.
  - The toast reads "Images added".

## 4. Frontend touchpoints

- **`types/board.ts`:** add `'image'` to `NodeType` and `ImageNode` to the `CanvasNode` union.
- **`ImageNodeView`:**
  - Render `<img loading="lazy" decoding="async" draggable={false}>` with `object-contain` and `pointer-events: none`, so drags still move the node.
  - Show the caption plus the device name, and an "Open" link to the raw URL.
  - On `onError`, `fetch` the URL once and show its status and `error`, because an `<img>` can't read the status.
- **`CanvasViewport`:** add the render case and a resize handle. Reuse the frame resize path, which saves through the batch PATCH.
- **Delete guards:** add `'image'` to the sticky/frame/memory checks in `App.tsx`, `useBoardStore.ts` and `CanvasViewport.tsx`.
- **`lib/tidy/layout.ts`:** set `DEFAULT_NODE_SIZES.image` to 360 × 280 and `MIN_NODE_SIZES.image` to 160 × 120. tsc enforces both.
- **Picker:**
  - `hubApi.listDeviceFiles(deviceId, q)` already lists only inside shared folders. Filter the results to the allowlisted extensions.
  - On pick, call `createOperatorNode` with the image fields.

## 5. QA checklist

Use an isolated hub and device; never touch the Operator's `~/.teef`.

1. Start the hub from `backend/`:

   ```
   go run ./cmd/teef start --foreground --no-sidecar --no-auth --addr :18080 --state-file /tmp/teef-img/state.json --pid-file /tmp/teef-img/teef.pid
   ```

2. Pass `--config /tmp/teef-img/device.json` to **every** teefd command.
   - The default is the Operator's `~/.teef/device.json`.
   - Without `--config`, `teefd pair` overwrites the Operator's pairing and stops their running teefd.
3. Do one run with auth on to cover the 401 case.

Endpoint checks:

- PNG, JPG, GIF and WebP return 200 with the headers above.
- A ~10 MB PNG loads in several chunks and the device stays online.
- 415: an `.svg`, a text file renamed to `.png`, and a directory named `x.png`.
- 403: `../` traversal, and an `in.png` symlink inside a shared folder that points outside it.
- 404 for a missing file.
- 413 for a 21 MB PNG.
- 503 with teefd stopped.
- 304 on a matching `If-None-Match`.

`create_image` checks:

- A bare path and an `@device>/path` reference both work.
- A path outside the shared folders is skipped.
- A duplicate is not added again.
- An existing frame title and a new frame title both work.
- With 13 paths, 12 are added.

Out of scope for v1: short IDs and @-mentions for image nodes, directory or glob expansion, thumbnails, SVG and HEIC.
