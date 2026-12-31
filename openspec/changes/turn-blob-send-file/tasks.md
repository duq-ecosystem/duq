## Implementation

- [x] 1.1 Write failing unit tests in `internal/agent/media_test.go` covering per-turn `blob_1..blob_N` and `"latest"` recording, `[blob_id=...]` metadata formatting, cross-turn isolation, approved tool blob continuity, `send_file(blob_id=...)` photo/document delivery, `blob.MimeType` inference, size limit enforcement, empty turn blobs, unknown `blob_id`, and 3-way mutual exclusion (`content`, `data_base64`, `blob_id`).
- [x] 1.2 Implement `turnBlobs`, `recordTurnBlobs`, turn-scoped `mediaTarget` binding, and `send_file` `blob_id` support in `internal/agent/media.go`, `internal/agent/calls.go`, and `internal/agent/turns.go`.
- [x] 2.1 Write failing unit tests in `internal/ui/tools/task_test.go` covering `ui_task(capture_screenshot=true)` unmarked (`marks=false`) final JPEG capture before temporary tab/window auto-close (for browser and screen domains, including when `vision=false` during intermediate steps) and verifying default `capture_screenshot=false` attaches zero outer blobs.
- [x] 2.2 Implement `CaptureScreenshot` on `uiTaskArgs` and pre-teardown unmarked final snapshot capture in `internal/ui/tools/task.go`.
- [x] 3.1 Verify `openspec validate --all --strict`, unit tests (`-race`), `golangci-lint`, `gitleaks`, and `gremlins` diff-mutation efficacy (`>= 60%`), and merge within the 3-minute CI/CD limit.

## Production verification

- [ ] P.1 Deploy to production and verify `duq-nest` headless Chromium renders a live TradingView BTCUSDT daily chart, captures an unmarked JPEG screenshot (`vision=true, marks=false` via direct browser tools and `ui_task(capture_screenshot=true)`), delivers it via `send_file(blob_id="latest")` with zero base64 tokens, and closes temporary tabs cleanly.
