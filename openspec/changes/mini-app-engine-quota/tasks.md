# Tasks: mini-app-engine-quota

## Implementation

- [x] 1. Add `GetQuota` to `proto/duq/engine/v2/engine.proto` and `GetEngineQuota` to `proto/duq/client/v1/client.proto`, and regenerate Go/TypeScript stubs via `buf generate`.
- [x] 2. Add `QuotaBucket`, `QuotaGroup`, and `Adapter.Quota` to `internal/engine/adapter`, implement `antigravity.Quota` (`agy usage --json`), and wire `remote.WithQuota` / `Client.Quota` in `internal/engine/remote` with unit tests.
- [x] 3. Add `EngineQuotaReader` and `WithEngineQuota` to `internal/client` (updating `TestPipelineActionsAndMethodsArePaired`) and wire `clientEngineQuota` in `cmd/duq` with unit tests.
- [x] 4. Render compact subscription quota indicators on `HomeScreen` and detailed per-group quota bars, percentages, reset countdowns, and `Refresh` on `EngineScreen` in `web/src` with Vitest tests.

## Production verification

- [ ] 5. Deploy to production, verify live `ClientService.GetEngineQuota` returns real Antigravity quota buckets, and verify the embedded Mini App bundle serves the quota UI.
