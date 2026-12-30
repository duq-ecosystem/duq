# Proposal: Engine subscription quota in Mini App

## Why

When Duq runs on a subscription CLI runtime such as Google Antigravity (`agy`), models share rolling 5-hour and weekly quota buckets. Today the owner has no visibility into remaining subscription limits or reset times inside the Telegram Mini App and would have to SSH into the server to run `agy usage`.

## What Changes

- Extend `internal/engine/adapter.Adapter` with an optional `Quota` callback and implement it in `internal/engine/antigravity` via `agy usage --json` using the adapter's isolated three-variable runtime environment.
- Add `GetQuota` to `duq.engine.v2.EngineService` (`internal/engine/remote`) so `duq` (`P-1`) can read live subscription quota groups and buckets from `duq engine` (`P-5`) without mounting the vendor runtime in the core container.
- Add `GetEngineQuota` to `duq.client.v1.ClientService` (`internal/client.EngineQuotaReader`, `WithEngineQuota`, `A-26`), with short TTL caching and `refresh` bypass in `cmd/duq`.
- Display compact primary 5h/weekly remaining quota meters inside the `Engine` hero card on `HomeScreen` and full per-group quota bars, percentages, reset countdowns, and a `Refresh` control on `EngineScreen`.

## Impact

- Capabilities: `engine-isolation`, `client-interface`, `mini-app`
- Code: `proto/duq/engine/v2/engine.proto`, `proto/duq/client/v1/client.proto`, `internal/engine/adapter`, `internal/engine/antigravity`, `internal/engine/remote`, `internal/client`, `cmd/duq`, `web/src`
