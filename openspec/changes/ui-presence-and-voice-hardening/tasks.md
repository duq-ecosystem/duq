# Tasks: UI Session Presence and Voice Hardening

## Implementation

- [x] 1. Fix cross-device voiceprint verification in `voice/src/duq_voice/speaker.py`, `session.py`, and `__main__.py` (20 ms silence trimming, `0.25` default cosine threshold, voiced raw + denoised candidate verification, and `"Voice filtered (speaker mismatch)"` HUD status) with unit tests.
- [x] 2. Upgrade `github.com/duq-ecosystem/cua` to `v0.3.0` and wire two-phase soft-pause / auto-resume vs hard click takeover, persistent UI-session lease (`ActStateWorking`, `ActStatePaused`), native `4px` click-through screen border (`desktop_linux.go`, `hud_windows.go`), and headed browser `Duq` presence overlay (`pkg/node/local`).
- [x] 3. Raise `ui_task` default chunk budget to `12`, add `domain="all"` (`browser_*` + `screen_*` on one target) with automatic task-tab cleanup, and add concise `ui_task` delegation guidance in `internal/persona/agent.md`.
- [x] 4. Run `openspec validate --all --strict`, `go test ./test/specs/...`, Go race tests, `golangci-lint`, and `pytest` in `voice/`.
