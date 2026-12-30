## 1. Context Window, Observation Masking & Background Watermark Compaction

- [x] 1.1 Add Gemini 4 model windows (`1,000,000` context / `65,536` output) to `internal/models/models.json` and update `internal/engine/antigravity` to use `adapter.Window.RequestBytes` (`len(req.System) + len(transcript.Prompt(req, true))`) with `<= 191,589`-byte chunked ACP `Prompt` seeding on cold fresh sessions.
- [x] 1.2 Implement Observation Masking in `internal/agent/context.go` (`state.request` preserves full `ToolResponse` payloads on the current turn and latest 2 completed non-silent turns, masking `> 512`-byte older tool outputs while keeping journal entries whole).
- [x] 1.3 Wire `CompactEngine` (`Engines[models.Cheap]`) and `CompactWatermark` (`75%` of `RequestBytes`) into `internal/agent` and `cmd/duq/core.go` for idle post-delivery background compaction with bounded `<= 1,200`-word summaries (`internal/agent/compaction.md`).

## 2. Pre-Seeded Single-Step Native MCP UI Executor

- [x] 2.1 Tear down the multi-chunk re-prompting state machine and `ui_finish` pseudo-tool in `internal/ui/tools/task.go`, replacing it with a single native `CheapEngine.Step` over a uniform MCP tool set (`browser_*`, `screen_*`, and target-pinned `host_exec`).
- [x] 2.2 Implement concurrent `sync.WaitGroup` first-frame prefetch (`ScreenWindows` + focused `ScreenSnapshot` and/or `BrowserTabs` + active `BrowserSnapshot`), `host_exec(background=true)` post-launch window wait + snapshot, `exec.ErrWaitDelay` tolerance in `internal/node/host/actions.go`, and automatic cleanup of temporary task-opened browser tabs.

## 3. SkyDive Dual-Loop Voice Plane & 3-Slot CheapEngine Pool

- [x] 3.1 Expand `levelSlots(models.Cheap)` in `cmd/duq/engine.go` to 3 warm slots (`"cheap"`, `"cheap-2"`, `"cheap-3"`).
- [x] 3.2 Bound `VoiceService.Brain` talker history to a compact sliding conversational tail (`<= 8` messages) with warm per-node `Session` reuse, and wire direct parallel `ui_task` execution in `internal/voice/brain/brain.go` with hang-up cancellation, `Speech.Converse` outcome delivery, and `CommitTalk` journaling.

## 4. Verification

- [x] 4.1 Run `openspec validate --all --strict`, `go test ./test/specs/...`, full `-race` tests, and Linux/Windows `golangci-lint` (`0 issues`).

## Production verification

- [ ] 5.1 Open PR, pass all CI checks within `<= 3m00s`, deploy to live production, and verify end-to-end voice + UI speed (`144 * 25` calculator + browser + mouse takeover) live on `laptop`.
