## 1. Schema, Secrets, and Proto Contracts

- [ ] 1.1 `internal/migrations/0010_voice.sql`: create `nodes`, backfill from `secrets`, seed `'voice'` in `channel_accounts`
- [ ] 1.2 `internal/secrets`: add `NodesTLS() Name` + tests
- [ ] 1.3 `proto/duq/voice/v1/voice.proto` and `proto/duq/node/v1/node.proto` (`InfoResponse` capabilities + `NodeVoiceService.Stream`) + `buf generate`

## 2. TLS Nodes, Speech Port, and Built-in Tools

- [ ] 2.1 `internal/tunnel/tls` + `internal/nodes/postgres` + `internal/nodes/link`: ECDSA P-256 TLS + SPKI pinning, `nodes` persistence, `NodeVoiceService.Stream` proxy to `P-7`
- [ ] 2.2 `internal/speech`, `internal/speech/grpc`, `internal/speech/speechtest`, `internal/speech/tools`: 3-method `Speech` port, `dialService` client, contract tests, and built-in tools (`voice_synthesize`, `voice_transcribe`, `voice_converse`, `set_reply`)

## 3. Channel, Journal, and Internal ACP Server

- [ ] 3.1 `internal/channel` & `internal/channel/telegram`: inbound voice download (`DUQ_VOICE_MAX_BYTES`) and `VoiceSender.SendVoice`
- [ ] 3.2 `internal/agent`: `kind: "talk"`, modality fields in `events.go`, `atomic.Pointer[Snapshot]`, `[channel: ..., modality: ..., reply_modes: ...]` context tag, non-expiring `owner-approval` during `talk`, and `kindApproval` completion hook
- [ ] 3.3 `internal/channel/voice` & `internal/voice/acpserver`: `"voice"` channel adapter + `acp.NewAgentSideConnection` dual-session server (`cheap` speculative talker + `default` agent)

## 4. Stack, Docs, and Verification

- [ ] 4.1 `cmd/duq`, `cmd/duq-node`, `deploy/compose.yaml`, `deploy/.env.example`, `.golangci.yaml`, `docs/architecture.md`, `docs/capabilities.md`
- [ ] 4.2 Run `go test -race ./...`, `golangci-lint run`, `buf lint`, `buf breaking`, `openspec validate --all --strict`
- [ ] 4.3 Production verification: Telegram voice note + modality switch, `voice_converse` proactive call, live duplex talk with pending `owner-approval` card in Telegram
