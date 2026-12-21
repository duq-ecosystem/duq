## Decisions

- **D-1** `ToolStore.SetTools(ctx, connector, tools)` replaces the kept tools with those given, states included.
  The merge by `Tool.Unchanged` moves to the manager, which reads the kept tools (it already does, for the names)
  and gives the final states. The merges of `postgres.go` and `connectorstest/store.go` are removed; the contract
  suite states the new duty. The race the scenario `A state set during a refresh lands on its tool` of
  `connector-hardening` guards stays guarded: the read, the merge and the write run inside the manager's existing
  lock of a connector; if there is none, the executor stops and reports.
- **D-2** `registry.Client` returns every active entry with its remotes as the registry gives them;
  `catalogue` holds the rule of `entry()` (a remote address Duq can reach, its transport, its headers).
- **D-3** `connectors.Servers.SignIn` hands the application the link and its `state` as two values; the adapter
  reads `state` out of the URL the SDK built. `signin.go` parses no URL.
- **D-4** `connectors.ErrTooLarge = errors.New("the answer is longer than Duq reads")`; `mcp/client.go` wraps it
  with the bound by `fmt.Errorf("... %d bytes: %w", …)` so that the text the owner reads is unchanged; if the present
  text cannot be kept word for word, the scenario that fixes it is restated in this change before the code.
- **D-5** The paths `/oauth/client.json` and `/oauth/callback` are the constants of `internal/connectors`;
  `internal/api/public.go` registers them by those constants.
- **D-6** `postgres.go` reads rows with `pgx.RowToStructByName` into unexported row structs of the adapter with
  `db` tags, mapped to the port's values; `Connector` and `Tool` of the port lose nothing.
- **D-7** Order: after `honest-failures` is on `master`.
