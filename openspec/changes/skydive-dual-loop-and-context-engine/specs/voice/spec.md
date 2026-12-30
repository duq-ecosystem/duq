## ADDED Requirements

### Requirement: Dual-loop voice plane with bounded sliding window, warm session reuse, and direct UI execution
`internal/voice/brain` SHALL bound live talker history to `<= 8` messages plus `Summary` and reuse a warm per-node `CheapEngine` `Session` while `Summary` is unchanged across 3 `models.Cheap` slots (`"cheap"`, `"cheap-2"`, `"cheap-3"`). When `brain.Config.UITask` is set, `Brain` SHALL offer `ui_task` (defaulting `target` to the speaking node), run it asynchronously alongside the spoken acknowledgement, cancel on `hang_up`, and announce completion via `Speech.Converse` and `CommitTalk`.

#### Scenario: Pipeline: Voice brain executes direct ui_task in parallel with spoken acknowledgement and announces outcome
- **GIVEN** `internal/voice/brain` configured with `CheapEngine`, `Speech`, `CommitTalk`, `EnqueueTask`, and `UITask`
- **WHEN** a voice utterance on `"laptop"` invokes `ui_task(goal="Compute 144 * 25 in calculator", domain="screen")` with spoken acknowledgement `"Считаю в калькуляторе."`
- **THEN** `Brain` immediately emits `BrainCommand` speaking `"Считаю в калькуляторе."` without waiting for `UITask` or calling `EnqueueTask`, executes `UITask` concurrently pinned to `"laptop"`, and upon `UITask` completion commits the UI outcome via `CommitTalk` and speaks the concise answer on `"laptop"` via `Speech.Converse`
