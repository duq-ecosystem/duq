## ADDED Requirements

### Requirement: Final unmarked screenshot capture on ui_task completion
`ui_task` SHALL accept optional `capture_screenshot` (default `false`). When `capture_screenshot` is `true` and the task completes (`status=completed`), `ui_task` SHALL capture one unmarked (`vision=true`, `marks=false`) JPEG screenshot of the active tab or window before auto-closing temporary tabs or windows and attach it to `tools.Result.Blobs`.

#### Scenario: Pipeline: ui_task captures unmarked final screenshot before closing temporary tabs
- **WHEN** `ui_task(domain="browser", capture_screenshot=true)` opens a temporary tab, runs its steps, and finishes with `status=completed`
- **THEN** `ui_task` captures one `vision=true, marks=false` JPEG on the active tab before auto-closing the opened tab and ending the session, and returns the JPEG in `tools.Result.Blobs`

#### Scenario: Headless browser chart screenshot sent to owner via send_file blob_id
- **GIVEN** the production installation with `duq nest` running headless Chromium
- **WHEN** a turn captures a rendered chart screenshot via `browser_snapshot(vision=true, marks=false)` or `ui_task(domain="browser", capture_screenshot=true)` and calls `send_file` with `blob_id="latest"`
- **THEN** Duq delivers the clean JPEG chart photo directly without base64 transcription and leaves zero leaked browser tabs on `nest`
