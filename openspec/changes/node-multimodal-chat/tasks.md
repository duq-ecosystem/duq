## Tasks

- [x] Validate OpenSpec change `node-multimodal-chat` with `openspec validate --all --strict`
- [x] Update `proto/duq/client/v1/client.proto` (`SendMessage`, `GetTurnMedia`, `MediaRef`), regenerate Go/TS bindings, and update `internal/client` + pairing tests
- [x] Add multimodal `IsAudio`/`IsVideo` (`internal/dialog`), `engine/antigravity` audio/video blocks, `channel/node` `EnqueueInbound`/`MediaSender`, and `agent` text-modality `node` turns + media extraction
- [x] Wire `clientMessenger`, `TurnMedia`, and always-on `node` channel in `cmd/duq`
- [x] Add Linux/Windows HUD keyboard focus, binary loopback proxy (`/<token>/send`, `/<token>/media`), and HUD composer + media preview UI in `internal/node/host` and `internal/node/voice`
- [x] Run full local checks (`openspec validate`, `go test ./test/specs/...`, `buf`, `golangci-lint`, `go test -race`, Windows build, `npm --prefix web test`)
