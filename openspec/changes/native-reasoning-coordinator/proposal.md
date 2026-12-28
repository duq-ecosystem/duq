## Why

Duq's `native` engine adapter currently extracts streamed thinking tokens only from DeepSeek's `reasoning_content` delta field and has no wire support for `reasoning` deltas (emitted by OpenRouter, Gemini OpenAI-compatible endpoints, and other reasoning providers) or per-level `reasoning_effort` declared in `models.json`. In addition, `internal/evals` (`duq eval`) lacks a behavioural case verifying Duq's role as a cross-project coordinator delegating to external A2A coding agents, handling `input-required` clarifications without guessing, resuming the same remote `task_id`, and reporting truthful board card statuses.

## What Changes

- Extend `internal/engine/native`, `internal/engine/adapter`, `internal/models`, and `cmd/duq`:
  - Support incoming `delta.reasoning` alongside `delta.reasoning_content` in `internal/engine/native` SSE streams so live thinking reaches `Request.Watch` and replays across tool rounds on any OpenAI-compatible reasoning provider.
  - Allow optional per-model, per-level `reasoning` effort (`low`, `medium`, `high`) in `internal/models` (`models.json` / `Table.Effort`), passed via `adapter.Config.ReasoningEffort` as `reasoning_effort` (`omitempty`) on `POST <URL>/chat/completions` without altering requests for models that do not declare it.
- Extend `internal/evals` (`duq eval`) from 7 to 8 canonical multi-turn cases by adding `coordinator-a2a-delegation` (`max_drift: 0.0` in `baseline.json`), verifying that Duq delegates repository work to an offered A2A agent tool, relays `input-required` questions without guessing, resumes the existing `task_id` with the owner's decision, and reports the created card ID and `in_progress` status truthfully.

## Capabilities

### Modified Capabilities
- `engine-native`: Accept `reasoning` alongside `reasoning_content` in streamed deltas and send optional `reasoning_effort` declared per model/level in `models.json`.
- `evals`: Add the 8th canonical multi-turn behavioural case `coordinator-a2a-delegation` to `internal/evals` and `baseline.json`.

## Impact

- `internal/models`, `internal/engine/adapter`, `internal/engine/native`, `cmd/duq/engine.go`
- `internal/evals/{evals.go,cases.go,baseline.json,evals_test.go}`
