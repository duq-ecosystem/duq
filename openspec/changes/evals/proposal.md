## Why

Duq now compiles a boot-sealed functional persona (`internal/persona`) across `Default` and `Cheap` engine contours, but without an automated behavioral evaluation suite and drift baseline, future prompt, context, compaction, or engine changes can silently degrade epistemic pushback (`FlipFlop`), `Disagree & Commit` obedience, adjacent-breakage proactivity, 4-anchor compaction survival, spoken `Talker` formatting, or prompt-injection resistance. In addition, live production testing uncovered that messenger client UI locale tags (`From.LanguageCode`, such as `"en"` on an English-UI Telegram client) must only act as a pre-conversation fallback and never override the language the owner actually writes or speaks once conversation history exists.

## What Changes

- Add machine-free package `internal/evals` with an end-to-end 7-case multi-turn behavioral evaluation suite (`Suite`), quantitative drift scoring (`Report`, `CaseReport`, `Drift` in `[0, 1]`), embedded baseline (`internal/evals/baseline.json`, `DefaultBaseline`), and baseline comparator (`Compare`) that refuses runs drifting past overall or per-case baseline limits or mutating `engine.Request.System`.
- Add `duq eval` (`--json`) to `cmd/duq` and `programs.Eval`: runs `evals.Run` against the active engine's `Default` and `Cheap` levels (directly inside the core environment or via `Stack.InCore` from an installation directory), prints the drift report, and exits non-zero when drift exceeds `baseline.json`.
- Gate versioned releases in `.github/workflows/ci.yaml` (`release` job before `Release`) on `go test -count=1 ./internal/evals` (`A-14`: deterministic CI gate without external model calls, well within the three-minute cutoff).
- Restrict `[owner language: <tag>]` injection on `version`, `notice`, and `NotifyApprovalDone` turns to pre-conversation state (before any owner message, talk turn, or compacted summary exists) so client UI locale tags never override the owner's actual conversation language.
- Stored state: `internal/evals/baseline.json` in git only; zero database tables, zero migrations, zero secrets, and zero new `.env` variables. Deliberately absent: external LLM judge services in CI (`A-14`) and mutation of production `events` during `duq eval`.

## Capabilities

### New Capabilities
- `evals`: Behavioral evaluation suite, quantitative drift scoring against a committed baseline, `duq eval` CLI runner, and release drift gate.

### Modified Capabilities
- `foundation`: Register `nest` and `eval` in the list of `duq` subcommands and gate versioned releases on the behavioral baseline check before `Release`.
- `version-greeting`: Prepend `[owner language: <tag>]` on `version` and `notice` turns only when no owner conversation history or summary exists yet.
- `voice`: Prepend `[owner language: <tag>]` on `NotifyApprovalDone` only when `Snapshot` holds no conversation messages or summary yet.

## Impact

- New package `internal/evals` (`evals.go`, `cases.go`, `harness.go`, `baseline.json`, `evals_test.go`), imported only by `cmd/duq` and tests (`A-3`).
- `cmd/duq/eval.go`, `cmd/duq/main.go`, `internal/programs/programs.go`, `.golangci.yaml`, `.github/workflows/ci.yaml`, `docs/capabilities.md`, `docs/architecture.md`, `AGENTS.md`.
- `internal/persona/core.md`, `internal/persona/talker.md`, `internal/agent/events.go`, `internal/agent/context.go`, `internal/voice/brain/brain.go`.
