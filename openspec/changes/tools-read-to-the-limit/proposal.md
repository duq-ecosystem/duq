## Why

The number of tools read of a server was not bounded where they enter (the audit of 22.12, F36). The client of the
servers appended the definition of every tool of every page, and `DUQ_CONNECTORS_TOOLS_LIMIT` was applied afterwards
by the manager, in `choose`. A server that pages without end filled the memory of the core for the length of the
timeout.

The origin is the port: `Servers.Tools` promised "every page" and took no bound, so the one bound of the tools
lived in the consumer of what was already read.

The tech lead's ruling of 22.12: the limit is on the definitions read; the port takes the limit and returns how
many more the server lists; the owner is told only that number, with no second bound.

## What Changes

- `Tools` and `SignIn` of `connectors.Servers` take the limit and return `connectors.Listing`: the definitions of
  the first tools, at most the limit, and the number of the tools past them. The client of the servers keeps
  nothing of a tool past the limit; it counts it.
- The manager asks with `DUQ_CONNECTORS_TOOLS_LIMIT`. The check of the limit leaves `choose`.
- **BREAKING** for what the owner reads: the limit is on the tools read, not on the tools kept. A tool left out
  among the first ones no longer makes room for a later one, and the tools past the limit are told as
  `<n> more` at the end of the line `Left out:`, without their names. The line of a connection, of a refresh and of
  the notice of a sign-in is written by the one function `leftOut`.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `connector-hardening`: the bound of the tools is on what is read, and the tools past it are counted.
- `connector-sign-in`: the scenario of the quoted notice, whose bound of one tool left `search` out by its name.

## Requirements of open changes this change builds on

- `outside-bound-one-rule`, `What a server sends is bounded`: this change's delta holds that change's text of the
  requirement with the bound of the tools and its scenarios changed, and the same sentence and scenarios are changed
  in that change's delta, so either order of the two archives leaves the same requirement.
- `outside-bound-one-rule` and `connector-error-kinds`, `The port connectors.Servers`: untouched. What the port
  takes and returns of the tools is a requirement of its own here.

## Impact

Code: `internal/connectors` (`Servers`, `Listing`), `internal/connectors/mcp` (`Tools`, `SignIn`, `list`),
`internal/connectors/connectorstest` (the servers in memory, one case of the suite of the port),
`internal/connectors/manager` (`definitions`, `exchange`, `keepTools`, `choose`, `leftOut`).
`deploy/.env.example`: the comment of `DUQ_CONNECTORS_TOOLS_LIMIT`.

Stored: nothing.

Dependencies: none added, none removed.

Deliberately absent:

- No second bound, of pages or of tools counted: the pages past the limit are read and counted within the timeout
  of the call, which bounds them as before.
- No names of the tools past the limit.
- No change of `DUQ_CONNECTORS_TOOLS_LIMIT` or of its reading.
