## Context

This change integrates `duq-voice` (`P-7`) with Duq (`P-1`, `P-2`, `P-4`, `P-5`). It builds on `engine-levels` (`Engines[models.Cheap]` + `Engines[models.Default]` running concurrently) and preserves all Duq architectural invariants:
- Real-time audio pacing, VAD, Smart Turn, and ONNX models live in `P-7` (`duq-voice`), never in `P-1` (`A-18` timer ban in `.golangci.yaml`).
- `P-1` owns the single Postgres journal (`events`), paired node registry (`nodes`), sealed secrets (`secrets`), and owner approval gate (`A-12`).
- External user audio never passes through `duq-hub`; devices connect directly to the owner's cloud Duq server (`DUQ_NODES_PORT` with ECDSA P-256 TLS + SPKI pinning) and `P-1` proxies `AudioUp`/`AudioDown` frames into `P-7` (`0.67 ms` measured overhead).

## Goals / Non-Goals

**Goals:**
- Complete, unambiguous database DDL, protobuf wire contracts, Go package boundaries, `depguard` rules, and Compose/env configuration so implementers have zero open questions.
- Unified memory across Telegram and live voice without polluting `events` with canceled speculations or prematurely expiring pending `owner-approval` cards.

**Non-Goals:**
- Embedding Python/ONNX inside `P-1` or linking GPL speech libraries into Go.
- Opening public HTTP ports on `P-1` (`DUQ_HTTP_PORT` remains bound to `127.0.0.1`).

## Decisions

### D-1. Database DDL (`internal/migrations/0011_voice.sql`)

```sql
-- +goose Up
-- Paired owner devices (P-4): their identity, audio capabilities, and lifecycle.
CREATE TABLE nodes (
    name         text        PRIMARY KEY CHECK (name ~ '^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$'),
    audio_in     boolean     NOT NULL DEFAULT false,
    audio_out    boolean     NOT NULL DEFAULT false,
    wake_word    boolean     NOT NULL DEFAULT false,
    version      text        NOT NULL DEFAULT '',
    paired_at    timestamptz NOT NULL DEFAULT now(),
    last_seen_at timestamptz
);

INSERT INTO nodes (name)
SELECT substring(name FROM 6)
FROM secrets
WHERE name LIKE 'node/%'
ON CONFLICT (name) DO NOTHING;

-- The owner's account in the internal live-voice channel (A-23).
INSERT INTO channel_accounts (channel, external_id, address, user_id)
SELECT 'voice', 'owner', 'voice', id
FROM users
WHERE owner
ON CONFLICT (channel, external_id) DO NOTHING;
```

**Journal `events.data` JSON additions (no `ALTER TABLE events` required):**
- `input.received`:
  - `kind`: adds `"talk"` alongside `"message"`, `"version"`, `"approval"`, `"notice"`, `"command"`.
  - `modality`: `"text" | "voice"` (`omitempty`).
  - `node`: paired node name (`omitempty`).
- `model.replied`:
  - `level`: `"default" | "cheap" | "strong"` (`omitempty`).
  - `modality`: `"text" | "voice"` (`omitempty`).
  - `interrupted`: `bool` (`omitempty`).
- Committed `talker` turns append one atomic batch via `journal.Append`:
  `[input.received(kind="talk", channel="voice", modality="voice", node=...), turn.started, model.replied(level="cheap", modality="voice", message=played_text, interrupted=...), turn.finished, answer.delivered]`.
  Canceled speculative turns append nothing.

### D-2. Protobuf Contracts

1. **`proto/duq/voice/v1/voice.proto`**: declares `VoiceService` (`Transcribe`, `Synthesize`, `Converse`, `Stream`), `AudioUp`, `AudioDown`, `Control`, matching `duq-voice` 1:1.
2. **`proto/duq/node/v1/node.proto`**:
   - Extend `InfoResponse` (backward compatible under `buf breaking`):
     ```protobuf
     bool audio_in = 3;
     bool audio_out = 4;
     bool wake_word = 5;
     ```
   - Add service on `P-1` `DUQ_NODES_PORT`:
     ```protobuf
     service NodeVoiceService {
       rpc Stream(stream duq.voice.v1.AudioUp) returns (stream duq.voice.v1.AudioDown);
     }
     ```

### D-3. Package Structure & Responsibilities (Go)

| Package | Imports / Role | Key Types & Behaviour |
|---|---|---|
| `internal/secrets` | `NodesTLS() Name` | Returns `"tls/nodes"` for the sealed ECDSA P-256 cert+key JSON. |
| `internal/tunnel/tls` | TLS + SPKI helper | Generates self-signed ECDSA P-256 cert on first start if `secrets.NodesTLS()` is absent; builds `credentials.TransportCredentials` for `P-1` and SPKI SHA-256 verifier for `duq-node` (`DUQ_NODE_TLS_PIN`). |
| `internal/nodes` & `internal/nodes/postgres` | Node registry port & PG store | `Store` (`Upsert`, `Touch`, `List`) backed by `nodes` table (`0011_voice.sql`). |
| `internal/nodes/link` | Node gRPC & audio proxy | Authenticates `duq-node-name` + `authorization`, updates `nodes` via `InfoResponse`, implements `NodeVoiceService.Stream` by overwriting `AudioUp.node` with the authenticated node name and proxying bidirectionally to `voicev1.VoiceServiceClient.Stream`. |
| `internal/speech` & `internal/speech/grpc` & `internal/speech/speechtest` | Speech port (`A-4`, 3 methods) | `Speech` interface (`Transcribe`, `Synthesize`, `Converse`), gRPC client dialed via `p.dialService(cfg.VoiceAddr)`, and `speechtest.Memory` + `Contract`. |
| `internal/speech/tools` | Built-in core tools | Registers `voice_synthesize`, `voice_transcribe`, `voice_converse`, `set_reply` (`Consequences: false`) through `approval.Gate`. |
| `internal/channel` & `internal/channel/telegram` | Modality & voice notes | `Inbound.Voice *VoiceAttachment`, `channel.VoiceSender` (`SendVoice(ctx, address, oggBytes)`). Telegram downloads `m.Voice` bounded by `DUQ_VOICE_MAX_BYTES`, passes bytes to `intake`, and sends voice replies via `SendVoice`. |
| `internal/channel/voice` | Internal `"voice"` channel | Registered in `internal/channel/registry`; enabled when `secrets.Channel("voice")` exists; delivers `ask_agent` prompts from `acpserver` into `intake` and streams completed answers + `kindApproval` completion notices back to `acpserver`. |
| `internal/voice/acpserver` | Internal ACP server (`:9093`) | Uses `github.com/coder/acp-go-sdk` `NewAgentSideConnection`. `cheap` session calls `Engines[models.Cheap].Step` over lock-free `atomic.Pointer[agent.Snapshot]` (sets `_meta.duq.eagerPartials = (engine == "native")`, commits `kind: "talk"` on completion); `default` session routes through `internal/channel/voice`. |
| `internal/agent` | Core turn & context updates | Adds `Snapshot()` (`atomic.Pointer[Snapshot]`) updated in `ledger.fold`; ignores `kind: "talk"` in `turns.advance` (already closed); skips `closeUnanswered` for `kind: "talk"`; notifies `acpserver` when `kindApproval` finishes; adds `[channel: ..., modality: ..., reply_modes: ...]` context prefix. |
| `cmd/duq` & `cmd/duq-node` | Composition roots | `cmd/duq` wires `DUQ_VOICE_ADDR`, `DUQ_VOICE_ACP_ADDR`, `DUQ_VOICE_MAX_BYTES`, `NodesTLS`, `speech`, `acpserver`, and `NodeVoiceService` on `DUQ_NODES_PORT`. `cmd/duq-node` reads `DUQ_NODE_TLS_PIN`. |

### D-4. `.golangci.yaml` (`depguard`) & Stack (`deploy/compose.yaml`, `deploy/.env.example`)

- Add `only-speech`, `only-speech-grpc`, `only-speech-tools`, `only-acpserver`, `only-nodes-postgres` import rules matching existing `only-*` rules in `.golangci.yaml`.
- Exception in `.golangci.yaml` (`forbidigo`): none needed in `P-1` because the `150 ms` wake-word arbitration window and `20 ms` pacer both live in `duq-voice` (`P-7`).
- `deploy/compose.yaml`:
  - `voice` (`P-7`): `image: ${DUQ_VOICE_IMAGE:-ghcr.io/duq-ecosystem/duq-voice:latest}`, `profiles: ["voice"]`, `cap_drop: [ALL]`, `no-new-privileges:true`, `networks: [voice]`, `volumes: [voice-models:/var/lib/duq-voice/models]`, `environment: { DUQ_VOICE_GRPC_ADDR: ":9094", DUQ_VOICE_BRAIN_TRANSPORT: "tcp", DUQ_VOICE_BRAIN_ADDR: "duq:9093" }`, `healthcheck` on gRPC health.
  - `duq` (`P-1`): adds `voice` network, `DUQ_VOICE_ADDR: voice:9094`, `DUQ_VOICE_ACP_ADDR: :9093`, `DUQ_VOICE_MAX_BYTES`, and publishes `${DUQ_NODES_PORT:?}:9090`.
- `deploy/.env.example`: adds `DUQ_VOICE_IMAGE` (empty by default; setting it activates the `voice` Compose profile), `DUQ_VOICE_ADDR`, `DUQ_VOICE_ACP_ADDR`, `DUQ_VOICE_MAX_BYTES`, `DUQ_NODE_TLS_PIN` (provisioned by `duq node --tls-pin` during `duq install`).

## Risks / Trade-offs

- **Exposing `DUQ_NODES_PORT` publicly on cloud host:** Mitigated by mandatory ECDSA P-256 TLS + SPKI pin verification (`DUQ_NODE_TLS_PIN`) + per-node 64-hex key authentication (`secrets.Node(name)`) before any `AudioUp` frame reaches `P-7`.
