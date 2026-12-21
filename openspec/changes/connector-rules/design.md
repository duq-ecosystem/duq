## Decisions

- **D-1** `ToolStore.ReplaceTools(ctx, connector, replace func(present []Tool) []Tool)` gives `replace` the kept
  tools and keeps the tools it returns, states included, and marks the connector connected, at once, as
  `Grants.Renew` does for a grant: in Postgres one transaction holding the connector's row locked (`SetState` takes
  the same lock first, so a state set lands before or after a replacement, never inside it); in memory under the
  store's mutex. The merge by `Tool.Unchanged` is written once, in the manager (`keepStates`), and passed as
  `replace`; the stores hold no rule. The contract suite states both duties: a store keeps the states it is given,
  and a state set while the tools are replaced is not lost.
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

## From the full reading of the connectors (every line, 21.12)

Each is a finding `F-n` of `full-scan-2026-12-21/result5.md` (and `result6.md` where named) in the process
directory; the executor reads the finding and the place whole, and stops and reports when the place is not as
described.

- **R-1** (F-1) `kept` returns the kept connector only when its address is the one asked for; another address under
  a taken name is refused with a text that names the name. Test first.
- **R-2** (F-2, F-3) A failure of the store or of the store of secrets is returned as an error from `Refresh` and
  from the check of a taken name, never told as the server's silence or as a free name. Tests first.
- **R-3** (F-4) `drop` forgets the secrets before it removes the connector.
- **R-4** (F-5) A sign-in ended by the removal of its connector tells the owner nothing: the cause of the
  cancellation is read by `context.Cause`. The test that removes a connector asserts that nothing is told.
- **R-5** (F-6) The test of the refused card of `connectors_set_tools` for a server that is not connected.
- **R-6** (F-8, with D-1) The rule "an unchanged tool keeps its state" lies in the manager once; both stores only
  replace. (F-9) `SetState` of an absent connector or tool is `ErrNotFound`, in the port's comment, in the contract
  suite, in both stores.
- **R-7** (F-10) `manager.New` is given the shipped servers as a value; `cmd/duq` loads `featured.json`. The tests
  give their own two servers; `connectAllFeaturedBut` and the exported `LoadFeatured` are deleted.
- **R-8** (F-14) `wrongArguments` is deleted: each managing tool decodes its arguments into its own struct with
  `DisallowUnknownFields`, and names what is missing. (F-15) The managing tools are built once, each with its own
  run; no `switch` beside the table.
- **R-9** (F-17) `ended` is renamed to what it tells. (F-19) The states are listed once, in the port. (F-21)
  `catalogue.search` is deleted. (F-20) `refresh` and `remove` are reserved names beside `connectors`.
- **R-10** (result6 F3) The text of a result is cut at a rune's boundary not past the bound. Test first, with a
  text that is not ASCII. (result6 F7) `tools.Arguments` in place of its copy in `internal/discovery`. (result6 F2)
  `check` returns the error of a schema that does not parse; arguments that are not JSON are an error result.
  Tests first.
- **R-11** Tests (F-25 … F-29): no `t.Helper()` in the bodies of the contract's scenarios; the contract gains the
  scenarios of R-6; `TestACallWhoseRenewalIsRefusedGivesALink` and `TestACallOfAServerThatSignedDuqOutGivesALink`
  become one, with the field `refusal` gone; `TestNoConnectorIsNamedConnectors` becomes a row of the names' table;
  `TestTheTokenGoesWithEveryCallAndNowhereElse` keeps only what it can show; `expire` is named for what it does.
- **R-12** (F-7) The ports `Servers` and `Registry` get in-memory implementations in `connectorstest`; the
  manager's tests use them, and no test of the manager builds `mcp.New`, `registry.New`, a registry handler or an
  authorization server. The tests that showed the adapter (the link's parameters, dynamic registration, a failing
  token endpoint) stay only beside the adapter, where they already exist.
- **R-13** Left to the owner, not done here: the bound of 500 characters of a searched description (result6 F4);
  the limits of a tool's name written in the application (F-16).
