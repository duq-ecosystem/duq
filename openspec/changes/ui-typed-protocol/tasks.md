## 1. Dependencies and Typed Engine Media Error

- [x] 1.1 Upgrade `github.com/duq-ecosystem/cua` to `v0.1.4` in `go.mod` and `go.sum`
- [x] 1.2 Add `ErrMediaUnsupported` to `internal/engine/engine.go` and wrap HTTP `400`/`415`/`422` media rejections in `internal/engine/native/{native.go,wire.go}` while preserving exact provider refusal text
- [x] 1.3 Add `TestPipelineNativeEngineMarksHTTP400Or422MediaRejectionsAsErrMediaUnsupported` in `internal/engine/native/media_test.go` covering media `400`/`415`/`422` (`true`), text-only `400` (`false`), and media `500` (`false`)

## 2. Zero-String-Scraping UI-Executor Protocol

- [x] 2.1 Add package-private typed `uiObservation` context capture in `internal/ui/tools/{tools.go,browser.go,screen.go}` for `ui.Snapshot` and `ui.ActResult`
- [x] 2.2 Refactor `internal/ui/tools/task.go` to add schema-validated `ui_finish(status, summary)`, consume typed `uiObservation` fields directly, and switch vision fallback to `errors.Is(err, engine.ErrMediaUnsupported)` (deleting all string prefix/attribute/error scrapers)
- [x] 2.3 Update `internal/ui/tools/task_test.go` to exercise `ui_finish` (`completed`, `needs_owner`, `interrupted`, invalid arguments), typed `ui.Snapshot`/`ui.ActResult` observation, and `engine.ErrMediaUnsupported` fallback, and pass `go test -short -race -cover -count=1 ./...` and `golangci-lint run`

## Production verification

- [ ] 3.1 Merge PR to `master`, verify CI and `release` deployment complete within 3 minutes, and run full post-deploy E2E across headless Chrome, X11+`AT-SPI2`+Duck HUD, `native` `ErrMediaUnsupported` fallback, and `cua v0.1.4` Wayland D-Bus portal
