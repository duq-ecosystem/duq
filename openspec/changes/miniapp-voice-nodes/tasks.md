## Implementation

- [x] Extend `proto/duq/client/v1/client.proto` (`GetStatusResponse`) and regenerate Go + TypeScript bindings
- [x] Add `Link.Connected()` in `internal/nodes/link` with unit test
- [x] Wire live `duq-voice` gRPC health check and merged `nodes` status into `internal/client` and `cmd/duq/client_status.go`
- [x] Harden `Agent.CommitTalk` and `Brain.commitPlayback` against empty text edge cases
- [x] Update Mini App `Home` and `System` views and Vitest tests in `web/src/`

## Production

- [ ] Verified live on production (`159.195.210.233`)
