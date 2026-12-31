## Why

Built-in UI tools (`browser_snapshot`, `browser_act`, `screen_snapshot`, `screen_act`) and MCP image tools attach binary screenshots to `tools.Result.Blobs` so the model can inspect them visually without bloating the Postgres `events` journal. However, `send_file` (`internal/agent/media.go`) currently accepts only `content` (UTF-8 text) or `data_base64` (base64-encoded binary data), and `ui_task` (`internal/ui/tools/task.go`) discards all inner screenshots before returning its text summary. As a result, a model cannot forward a screenshot captured from headless Chromium (such as a rendered HTML5 Canvas / WebGL chart) or an MCP tool to the owner's chat via `send_file`, because vision models see `tools.Blob` pixels rather than base64 text and cannot transcribe 150 KB of base64 tokens reliably or cheaply.

## What Changes

- Attach a thread-safe per-turn `turnBlobs` buffer to `mediaTarget` in `internal/agent` (`media.go`, `calls.go`, `turns.go`), scoped strictly to a single turn's execution context.
- Whenever any tool call in a `channel.MediaSender` turn returns non-empty `tools.Result.Blobs`, assign sequential 1-based identifiers `blob_1`, `blob_2`, ... (plus `"latest"` resolving to the most recently recorded blob in that turn) and append `[blob_id=blob_<n> mime=<mime> bytes=<len>]` to `tools.Result.Content` so every engine adapter (`native`, `claude`, `antigravity`) sees the reference immediately.
- Extend `send_file` (`internal/agent/media.go`) with `blob_id`, mutually exclusive with `content` and `data_base64` (`provide exactly one of content, data_base64, or blob_id`), defaulting `mime_type` from `blob.MimeType` when `args.MimeType` is omitted and delivering the raw bytes directly via `SendPhoto` / `SendDocument` at zero base64 token cost.
- Add optional `capture_screenshot` (default `false`) to `ui_task` (`internal/ui/tools/task.go`) so delegated UI tasks that complete (`status=completed`) can capture one final unmarked (`vision=true`, `marks=false`) JPEG screenshot of the active tab or window into `tools.Result.Blobs` immediately before auto-closing temporary tabs/windows and ending the UI session.

## Storage and Deliberate Absences

- **Stored in Postgres (`P-2`)**: No new tables or columns. `events` continues to store only compact text notes (`[image: <mime>, <bytes> bytes]` and `[blob_id=...]`) without persisting ephemeral screenshot bytes (`A-6`).
- **Deliberately absent**: No cross-turn in-memory blob cache (`A-6`), no temporary files on disk, no new configuration variables (`DUQ_MEDIA_SEND_MAX_BYTES` bounds `blob_id` sends identically to `content` and `data_base64`), and no intermediate `ui_task` screenshots leaked into the main turn context when `capture_screenshot` is `false`.

## Capabilities

### Modified Capabilities
- `images-and-files`: Per-turn `turnBlobs` tracking (`blob_1..blob_N` and `"latest"`), `[blob_id=...]` tool result metadata lines, and zero-base64 `send_file(blob_id=...)` delivery with `blob.MimeType` inference.
- `browser`: Optional `capture_screenshot` on `ui_task` capturing one clean unmarked (`marks=false`) final JPEG blob before temporary tab/window teardown.

## Impact

- Pure in-memory per-turn wiring inside `internal/agent` and `internal/ui/tools` with zero new dependencies, proto changes, migrations, or environment variables.
- Package line budget: `+120` working lines in `internal/agent` (`media.go`, `calls.go`, `turns.go`) and `+75` working lines in `internal/ui/tools` (`task.go`), covered by parallel `-race` unit tests.
