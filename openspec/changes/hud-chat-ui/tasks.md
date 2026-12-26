## Tasks

- [x] Validate OpenSpec change `hud-chat-ui` with `openspec validate --all --strict`
- [x] Add `ClientService.WatchActivity` server-streaming RPC, streaming auth interceptor, and `activitySignal` journal notifier in `cmd/duq` + unit tests
- [x] Implement RFC 6455 `/<token>/ws` and `WatchActivity` `application/connect+json` stream client in `internal/node/host` + WebSocket unit tests
- [x] Redesign `internal/node/host/ui/*` into an airy translucent smoked-glass WebSocket chat without a manual refresh button or sub-header bar
- [x] Run full local checks (`openspec validate`, `buf`, `golangci-lint`, `go test -race`, Windows cross-compile, `npm --prefix web test`) and verify composited screenshot on `DISPLAY=:0`
