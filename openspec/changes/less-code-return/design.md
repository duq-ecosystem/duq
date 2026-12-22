## Decisions

- **D-1** `server` in `cmd/duq/core.go` calls `mcp.New`, `connectorsregistry.New`, `manager.New`,
  `manager.NewProvider` and `discovery.New` itself and joins their errors; the engine built before them is closed
  once for any of them.
- **D-2** `engineService(adapter)` returns `runtimeService` or `CoreService`; `start`, `readStatuses` and
  `signInEngine` take the adapter or the service; `configuration.text` sets `COMPOSE_PROFILES` from
  `adapter.Runtime`.
- **D-3** `withRequestID(log, next)` compares the request's pattern with `healthRoute`; `lookup` reads
  `requestIDHeader` of the response.
- **D-4** `notesSince` converts a note by `agent.Note(n)`.
