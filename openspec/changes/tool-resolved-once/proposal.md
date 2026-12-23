## Why

A refactoring: nothing the owner observes changes. Two concepts of the tools and of the connectors each had more
than one form.

- **The name of a tool was resolved on every layer.** `tools.Provider.Call` took a name, and each provider between
  the engine and the server found the tool again by that name: the discovery listed the wrapped provider and looked
  the name up, the gate listed it again and looked the name up, the connectors' manager read the store again and
  looked the name up. One `tool_call` of a server's tool read every connector with its tools from Postgres three
  times, and the three lookups were three rules that had to agree. They did not: a deferred tool called by its own
  name passed the discovery to the wrapped provider, and `connector-faults` closed that with a second path of the
  check of `tool_call`.
- **`connectors.Kind` had three values of which one was read.** The manager signs in again, or removes a connector,
  for `Refused`, and tells `Answered` and `Unreachable` with the same words; nothing else reads the kind.

## What Changes

- `tools.Tool` carries its `Call`. A name becomes a tool in one place, `tools.ProviderFunc`, the provider of a
  function that lists: its `Call` lists once and runs the `Call` of the tool of that name. The gate, the discovery,
  the connectors' manager and the tools a served engine is given are each such a function, and each gives a tool it
  wraps the `Call` that wraps the tool's own. A tool found once is called without being looked up again: one
  `tool_call` reads the connectors once.
- `Gate.ExecuteApproved` finds the tool of an approved call by the same rule: `Call` of the provider it wraps, by
  the name the journal holds. After a restart it lists the provider as it is then.
- A deferred tool is offered under no name of its own. A call that names it itself, not through `tool_call`, is a
  call of a tool the discovery does not offer: the result of an unknown tool, and nothing runs. No engine makes such
  a call: each calls only a tool it was listed. The second path of the check, and its requirement, are removed.
- `connectors.Failure` says whether the server refused Duq, `Refused`, and its cause. The type `Kind` and the kinds
  `Answered` and `Unreachable` are deleted.
- Deleted: `manager.Provider` with `Call`, `index` and `managed`, the types `managing` and `serverTool`;
  `discovery.Provider` with its `Call`; the gate's `turnView`; `remoteTools` as a type; the lookup by name in
  `Manager.call`; `connectors.Kind`, `connectors.Answered`, `connectors.Unreachable`.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `architecture`: the port `tools` — a tool carries its call, and a name becomes a tool in one place.
- `tool-discovery`: how the discovery wraps a provider; the requirement of a deferred tool called by its own name
  is removed.
- `external-connectors`: the port `connectors.Servers` names a refusal and no other kind; the failure of an embedded
  resource without a resource.
- `connector-hardening`: the failure of a response past the bound names no kind.
- `connector-sign-in`: the failures of a renewal name a refusal and no other kind.

## Requirements of open changes this change builds on

Three requirements this change modifies were last written by changes that are merged and not yet archived. Each is
taken here as that change left it, and only the words of the kinds differ:

- `The port connectors.Servers` of `external-connectors` and `The errors of a bounded answer` of
  `connector-hardening`, as `outside-bound-one-rule` wrote them.
- `The libraries of connector-sign-in` of `connector-sign-in`, as `connector-error-kinds` wrote it.

This change is archived after both.

## Impact

Code: `internal/tools`, `internal/tools/toolstest`, `internal/approval`, `internal/discovery`,
`internal/connectors` (`ports.go`), `internal/connectors/manager`, `internal/connectors/mcp`,
`internal/connectors/connectorstest`, `internal/engine/remote` (`server.go`: the tools of a served request).

Stored: nothing. The journal holds an approved call as before, by the tool's name and its frozen arguments.

Dependencies: none added, none removed. The import rules of `.golangci.yaml` do not change.

Deliberately absent:

- No cache of the tools between two calls: every call lists the provider at that call, so a tool set to `asks` or
  `off`, or removed, between two calls is what the next call finds.
- No change of the engines: an engine calls `Request.Tools.Call` with the name the model gave, as before.
- No second way to call a deferred tool.
