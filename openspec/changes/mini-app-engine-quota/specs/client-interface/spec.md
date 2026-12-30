## ADDED Requirements

### Requirement: ClientService serves engine subscription quota
`ClientService` SHALL expose `GetEngineQuota(GetEngineQuotaRequest) returns (GetEngineQuotaResponse)` authenticated by the launch/node auth interceptor, delegating 1-to-1 to `client.EngineQuotaReader` (`Quota(ctx, refresh)`), and returning `unimplemented` when `WithEngineQuota` is unset (`A-26`).

#### Scenario: Pipeline: ClientService GetEngineQuota delegates to EngineQuotaReader
- **GIVEN** `client.Handler` wired with `WithEngineQuota` returning subscription quota groups for `"antigravity"`
- **WHEN** `GetEngineQuota` is called with `refresh: false` and `refresh: true`
- **THEN** `ClientService.GetEngineQuota` forwards `refresh` to `EngineQuotaReader.Quota` and returns `engine`, `supported`, and mapped `QuotaGroup` buckets
