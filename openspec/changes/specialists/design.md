# Design

## Context

Corrects `specialists` (archived): the branch in the node's `delegate` between running a specialist and calling a
runner is replaced by one port. Scenario names refer to the spec delta of this change; every scenario of the
capability's spec stays green unchanged.

## Decisions

### D-1 One port

`internal/agents`: `Agent.Runner` becomes a value every domain has, `Runner engine.ToolServer`. `agents.Load` gains
the argument `standard func(name string) engine.ToolServer`: for a domain without `runner` in `domain.json` the
runner is `standard(<name>)`. `Agent` gains `Hosted bool`, true for those domains; only the standard runner reads
`Instructions` and `Tools`.

`internal/node/tools.go`:

- The node generates the secret and opens the listener before it loads the domains, so that
  `standard(name)` returns `{Name: name, URL: "http://<addr>/domains/<name>", Secret: <the node's secret>}`.
- `delegate` is one path for every domain: `Set.Specialist(agent)`, then the existing `run(ctx, specialist.Runner,
  task)` (go-sdk client, tool `run`), then the log line `delegation done`. It no longer calls the engine.
- The HTTP handler behind the secret check routes by path: `/domains/<name>` of a hosted domain goes to that domain's
  MCP server, any other path under `/domains/` answers 404, every other path goes to the lead's server (`delegate`),
  as before.
- For every hosted domain one `mcp.Server` named `<name>` with one tool `run`, description
  `Run one task of the domain and return its result.`, input `{task: "Everything needed to do the work"}`: it calls
  `engine.Turn(ctx, Request{Text: task, System: Instructions, Tools: Tools}, emit)` with an `emit` that drops the
  events, logs `run done` with the fields `domain` and `outcome` (`answered` or `failed`), and returns the answer as
  text or the error as the tool error.

The node calls its own standard runner over the loopback address, like any other runner. That hop is the price of
one interface; nothing else is added.

### D-2 Tests

The node's secret is not known outside the node, so the standard runner is reached in tests the way production
reaches it. The engine double gains `!run <domain> <task…>`: it calls the tool `run` of the session's MCP server
`duq` at the path `/domains/<domain>` of that server's URL, with that server's headers, after the same two permission
requests as `!tool`, and answers `ran: <text>`, `run failed: <error text>`, or `run status: <HTTP status>` when the
MCP `initialize` is refused with an HTTP status.

`test/e2e/specialists_test.go`: one test per scenario. "Standard runner refuses a request without the secret" posts
to the address of the node's `tools listening` line with `net/http`.

The adapter's permission rule (design D-4 of the archived change) already allows the session's server `duq`; it is
not changed.

### D-3 Documents

`docs/architecture.md`, A-21 gains: "The node reaches every domain through one interface, the tool `run` of the
domain's runner; a domain without a runner of its own gets the node's standard runner." `README.md`, section
"Domains": both forms are one interface; a domain made of files is served by Duq's standard runner.

## Risks / Trade-offs

- A delegation to a hosted domain now holds two loopback HTTP requests open instead of one.
- The lead's model could call a standard runner directly, since it holds the node's secret for `delegate`; it reaches
  the same specialist it could reach through `delegate`, nothing more.
