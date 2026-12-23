## Why

Duq currently supports text-only Telegram turns. To deliver both live full-duplex voice conversations through owner devices (`duq-node`, mobile/Linux/smart speakers) and Telegram voice messages / text narration tools while keeping all heavy Python/ONNX speech models isolated from the Go core (`P-1`), Duq needs:
1. Compose service `voice` (`P-7`, running `duq-voice`) on an isolated internal network with `duq` core (`P-1`), holding zero Duq secrets and zero public ports.
2. The `speech` port (`internal/speech`) and built-in speech tools (`voice_synthesize`, `voice_transcribe`, `voice_converse`, `set_reply`) inside `P-1`, plus Telegram voice-message intake and modality-aware replies.
3. An internal ACP server (`internal/voice/acpserver`) and `"voice"` channel adapter (`internal/channel/voice`) so `duq-voice` connects to Duq with the same dual-session ACP protocol it uses with Antigravity CLI and Claude Code, while unlocking Duq-native capabilities: `cheap`-tier speculative talker over a lock-free context snapshot (`atomic.Pointer[Snapshot]`), atomic `kind: "talk"` journal commits with `played_text` (never polluting Postgres with canceled speculations and never closing pending `owner-approval` cards in Telegram), unified `Telegram ↔ Voice` history, and proactive voice initiation.
4. Direct TLS + SPKI-pinned `DUQ_NODES_PORT` (`9090`) on the owner's cloud Duq server (`P-1`) proxying authenticated `duq-node` `AudioStream` frames into `P-7` (`0.67 ms` measured overhead) without routing user audio through `duq-hub`.

## What Changes

- Add Compose service `voice` (`P-7`, `DUQ_VOICE_IMAGE`) on internal network `voice` with `duq` (`P-1`), exposing `VoiceService` (`:9094`) to `P-1` and dialing `P-1`'s internal ACP listener (`:9093`).
- Add `proto/duq/voice/v1/voice.proto` and extend `proto/duq/node/v1/node.proto` with node audio capabilities (`audio_in`, `audio_out`, `wake_word`) and `NodeVoiceService.Stream`.
- Add migration `internal/migrations/0010_voice.sql` creating table `nodes`, backfilling existing `node/*` secrets, and seeding the owner's `'voice'` account in `channel_accounts`.
- Add `secrets.NodesTLS()` (`tls/nodes`) storing the ECDSA P-256 TLS keypair for `DUQ_NODES_PORT`, plus `DUQ_NODE_TLS_PIN` verification on `duq-node`.
- Add `internal/speech`, `internal/speech/grpc`, `internal/speech/speechtest`, `internal/speech/tools`, `internal/channel/voice`, `internal/voice/acpserver`, and `internal/nodes/postgres`.
- Extend `internal/channel` & `internal/channel/telegram` for incoming/outgoing voice notes (`DUQ_VOICE_MAX_BYTES`), and `internal/agent` for modality tags (`[channel: ..., modality: ..., reply_modes: ...]`), lock-free `Snapshot` reads, and atomic `kind: "talk"` events.

## What is stored

- **Postgres table `nodes`** (`0010_voice.sql`): paired device registry (`name`, `audio_in`, `audio_out`, `wake_word`, `version`, `paired_at`, `last_seen_at`) so the model knows which room/device can be targeted by `voice_converse` even when `secrets.Store` has no `List`.
- **Postgres table `secrets`**: `tls/nodes` (sealed XChaCha20-Poly1305 ECDSA P-256 cert+key) and `channel/voice` (marker enabling built-in `internal/channel/voice` via `addedChannels`).
- **Postgres table `channel_accounts`**: `'voice'` account for the paired owner.
- **Postgres table `events`**: reuses existing `events` table (`0001_schema.sql` + `0003_events_json.sql`), adding optional JSON fields `modality`, `node` on `input.received` (plus `kind: "talk"`), and `level`, `modality`, `interrupted` on `model.replied`.

## What is deliberately absent

- Routing user audio through `duq-hub`, Iroh, Tailscale, LiveKit, Pipecat, WebRTC/TURN, or browser clients.
- Writing canceled speculative `talker` drafts into Postgres `events`.
- Closing open `owner-approval` cards in `DUQ_DEFAULT_CHANNEL` when `talker` speaks during a pending approval.
- Manual per-user voice model configuration or separate talker engine selection.

## Capabilities

### New Capabilities

- `voice`: live duplex voice over `duq-node`, Telegram voice messages with modality choice, built-in speech tools, and internal ACP brain integration backed by `duq-voice` (`P-7`).

### Modified Capabilities

- `architecture`: adds `P-7` (`voice`), updates `A-17` (internal ACP on private `voice` network), adds `A-25` (real-time audio pacing/VAD stays in `P-7`; `P-1` keeps single-turn ledger).
- `foundation`: adds `voice` service/network to `deploy/compose.yaml` and voice variables to `deploy/.env.example`.
- `node-link`: secures `DUQ_NODES_PORT` with ECDSA P-256 TLS + SPKI pinning, persists node metadata in `nodes`, and proxies `NodeVoiceService.Stream` to `P-7`.
- `secrets`: adds `secrets.NodesTLS()` (`tls/nodes`).
- `input-types`: adds `kind: "talk"` and `modality`/`node` fields on `input.received`.
- `telegram-text-turn`: handles incoming Telegram voice notes and outgoing `SendVoice` replies.
- `owner-approval`: keeps pending approval cards in `DUQ_DEFAULT_CHANNEL` open during `kind: "talk"` turns and notifies `duq-voice` when a `kindApproval` turn finishes.

## Impact

- `deploy/compose.yaml`, `deploy/.env.example`, `.golangci.yaml`, `docs/architecture.md`, `docs/capabilities.md`.
- `proto/duq/voice/v1/voice.proto`, `proto/duq/node/v1/node.proto`, `internal/gen`.
- `internal/migrations/0010_voice.sql`, `internal/secrets`, `internal/nodes/*`, `internal/speech/*`, `internal/channel/*`, `internal/voice/acpserver`, `internal/agent/*`, `cmd/duq/*`, `cmd/duq-node/*`.
