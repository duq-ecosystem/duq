## Context

Tool calls returning raster images (`browser_snapshot`, `browser_act`, `screen_snapshot`, `screen_act`, and MCP `*sdk.ImageContent`) populate `tools.Result.Blobs` (`[]tools.Blob`). Every model-level tool invocation in `P-1` — across `native`, `claude`, and `antigravity` (`remote.Client` executing `RunResponse_ToolCall` in `P-1`), `tool_call` discovery, and `approvals.runApproved` — passes once through `runCall` in `internal/agent/calls.go`. Meanwhile, `ui_task` executes an inner `CheapEngine.Step` over target-pinned UI tools and tears down temporary tabs/windows in `taskRunner.finalize` before returning an outer `tools.Result` with no blobs.

## Mechanisms

1. **Per-turn `turnBlobs` buffer (`internal/agent/media.go`, `turns.go`, `calls.go`)**:
   - `turnBlobs` holds a `sync.Mutex` and `items []tools.Blob` for concurrent tool calls within one turn.
   - `turns.step` binds `mediaTarget` (with `blobs: newTurnBlobs()`) onto the turn context via `tr.bindTurnMedia` when the turn's channel implements `channel.MediaSender`, and `withMediaSender` preserves any `turnBlobs` already present on `ctx` across `approvals.prepare` and `turns.bindReplySenders` while isolating separate turns.
   - In `runCall` (`internal/agent/calls.go`), when `err == nil`, `recordTurnBlobs(ctx, res)` records every blob with `len(b.Data) > 0` as `blob_1`, `blob_2`, ... (1-based index into `items`) and appends `[blob_id=blob_<n> mime=<mime> bytes=<len>]` lines to `res.Content` (`mime` defaulting to `application/octet-stream` when empty).

2. **`send_file` `blob_id` resolution (`internal/agent/media.go`)**:
   - `sendFileArgs` adds `BlobID string` (`json:"blob_id,omitempty"`).
   - `decodeSendFilePayload` enforces strict 3-way mutual exclusion across `content`, `data_base64`, and `blob_id`, returning `provide exactly one of content, data_base64, or blob_id` whenever zero or more than one source is provided.
   - `turnBlobs.lookup` resolves `"latest"` to `items[len(items)-1]` and `"blob_<n>"` (canonical base-10 integer `1 <= n <= len(items)`) to `items[n-1]`, returning clear error messages when no blobs were recorded in the turn or when the identifier is unknown.
   - When `args.MimeType` is empty, `decodeSendFilePayload` falls back to `blob.MimeType` before filename extension inference so JPEG/PNG/WebP blobs route accurately to `SendPhoto` (unless `as_document` is `true`) within `DUQ_MEDIA_SEND_MAX_BYTES`.

3. **Optional `ui_task` unmarked final screenshot (`internal/ui/tools/task.go`)**:
   - `uiTaskArgs` adds `CaptureScreenshot bool` (`json:"capture_screenshot,omitempty"`).
   - `taskRunner` tracks the latest active `activeTabID`, `activeWindowID`, and `lastDomain` observed during `ui_task` steps (clearing `activeTabID` if that tab was explicitly closed).
   - In `taskRunner.finalize`, when `status == statusCompleted && r.captureScreenshot`, `captureCleanScreenshot` invokes `browser_snapshot` (or `screen_snapshot` for screen workflows) directly with `vision: true, marks: false` before `autoCloseOpenedTabs` and `endSessions` close temporary tabs/windows, attaching the resulting unmarked JPEG `tools.Blob` to `ui_task`'s outer `tools.Result.Blobs`.
