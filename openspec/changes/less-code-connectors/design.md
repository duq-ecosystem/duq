## Decisions

- **D-1** `resolution` holds the connector and the refusal only. `Manager.Connect` calls `connect` for every
  resolution that is not refused; `Store.Add` answers `ErrExists` for a kept name and `connect` goes on with the
  kept connector, as it did for the tool.
- **D-2** `manager.New` builds `&vault{...}`; `newVault` is removed.
- **D-3** `told` calls `f.failed` first, when the server failed, the sign-in undoes something and it gave no link,
  and takes its error as the core's error of the cases that follow.
- **D-4** `connectorstest.Grants` keeps grants in memory under a mutex; `Keep` and `Renew` return `Failed` when it
  is set; `Renew` gives the last kept grant and keeps a different one. The doubles `grants` and `failingGrants` of
  `internal/connectors/mcp/signin_test.go` are removed.
