# Change: Unified Voice Pipeline

## Why

Previously, `duq-voice` (P-7) connected to `duq` (P-1) over an internal ACP server (`internal/voice/acpserver`) and a synthetic `"voice"` channel (`internal/channel/voice`), while `DUQ_VOICE_ACP_ADDR` exposed a separate listener on `:9093`. That split created three problems:

1. **Duplicate protocol & fake channel:** ACP over TCP duplicated gRPC, and `"voice"` polluted `channel_accounts` and `messengerChannels` even though voice happens on paired nodes (`duq-node`), not as a separate messenger platform.
2. **Chronology & session-cache hazards:** When a fast `kind="talk"` turn completed while a `Default` turn was in flight, appending the `Default` turn's user message at `turn.started` interleaved it before the `talk` turn's exchange, broke chronological order, risked `compact` dropping turns by `e.turn <= through`, and left stale `s.session` IDs.
3. **Limited speech tools:** `voice_synthesize` and `voice_transcribe` only accepted/returned inline strings/base64 and could not read/write workspace files or send synthesized voice notes directly to the active channel.

## What Changes

- **Remove `internal/channel/voice` and `internal/voice/acpserver`**: Delete both packages, drop `DUQ_VOICE_ACP_ADDR`, `DUQ_VOICE_BRAIN_TRANSPORT`, and `DUQ_VOICE_BRAIN_ADDR` from `deploy/compose.yaml` and `deploy/.env.example`, add migration `0014_drop_voice_channel.sql` to remove `channel = 'voice'` from `channel_accounts`, and simplify `cmd/duq/client_status.go` (`messengerChannels` filter removed).
- **Add `internal/channel/node`**: A real `channel.Channel` (`Name() == "node"`) for delegated voice tasks (`Enqueue` -> `Receive`) and proactive node speech (`Send` -> `speech.Speech.Converse`, non-fatal when offline).
- **Add `internal/voice/brain`**: Connects to `VoiceService.Brain(stream BrainCommand) returns (stream BrainEvent)` over the existing `DUQ_VOICE_ADDR` gRPC connection with exponential-backoff reconnect, runs `CheapEngine` speculation with `ask_agent` -> `nodeChannel.Enqueue`, cancels stale speculations without journal side effects, commits played replies via `CommitTalk`, and announces `NotifyApprovalDone` on the last active node.
- **Unify `internal/agent` source tags & strict completion-time chronology**:
  - `intake.go` resolves `ch.Name() == "node"` directly to `owner` without `channel_accounts` lookup and records `Modality: "voice"`, `Node: m.Address`.
  - `messageSeen()` prepends `[channel: node/<node>, modality: voice]`, `[channel: <ch>, modality: voice, reply_modes: text,voice]`, or `[channel: <ch>, modality: text]` for `kindMessage` and `kindTalk`.
  - `events.go` / `context.go` buffer `t.messages` on `turn` at `start`/`joined` and flush atomically into `s.context` at `reply` (or `finish` on failure); `talkGen` invalidates `s.session` whenever a `Cheap`/`kindTalk` turn completes during an in-flight `Default` turn; `summarising` and `compact` operate in slice order (`lastIdxOf(d.Through)+1`).
  - `Snapshot` includes `ActiveTasks []string` for the fast talker.
- **Upgrade `internal/speech` & `internal/speech/tools`**: Add `WithAudioSender`/`SendAudio`, wire it in `internal/agent/turns.go` for `channel.VoiceSender`, and extend `voice_synthesize` (`input_path`, `output_path`, `send_to_channel`) and `voice_transcribe` (`file_path`, auto-detected `mime_type`, `output_path`).
- **Fold `duq-voice` into `voice/` & single `DUQ_IMAGE`**: Move the Python/ONNX speech service into `voice/`, bundle Python 3.12 + `libopus0` into `Dockerfile`, run the `voice` Compose service directly on `${DUQ_IMAGE:?}` without `DUQ_VOICE_IMAGE` or `DUQ_VOICE_ADDR` in `.env.example`, and test `voice/` in `.github/workflows/ci.yaml`.
- **Update architecture docs & linter rules**: Update `docs/architecture.md` (`A-15`, `A-17`, `A-24`, `A-25`), `AGENTS.md`, and `.golangci.yaml`.

## Impact

- Affected specs: `voice`, `foundation`, `channels-one-path`, `telegram-text-turn`, `start-signal`, `prompt-cache`, `owner-approval`, `architecture`.
- Affected code: `voice/`, `Dockerfile`, `.github/workflows/ci.yaml`, `sonar-project.properties`, `internal/channel/node`, `internal/voice/brain`, `internal/agent`, `internal/speech`, `internal/speech/tools`, `internal/channel/registry`, `internal/install`, `internal/migrations`, `cmd/duq`, `deploy/`, `test/compose`, `.golangci.yaml`, `docs/architecture.md`, `AGENTS.md`.
- Removed code: `internal/channel/voice`, `internal/voice/acpserver`.
