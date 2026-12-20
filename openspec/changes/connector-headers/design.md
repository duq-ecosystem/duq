## Context

`internal/connectors/manager.go`: `waiting` returns the first header of a connector that is required and secret and
has no kept value; `needsKey` marks a server of the catalogue by "required and secret"; `Key` fills the declared
value by `fill` and answers `… declares the header <name> with no place for the key.` when the value is a constant;
`read` and `Provider`'s call give the client `mcp.Server{Headers: keys}`, the kept values only. The text of a
failure is `<title> did not connect: ` and the error of the client, which the MCP SDK prefixes with
`calling "<method>": `.

## Goals / Non-Goals

**Goals:** a server that declares a required header gets it; the spec states the text the owner reads.

**Non-Goals:** optional headers; a second place for a header's value.

## Decisions

### D-1. One rule says whether a header is asked

A function `asked(value string) bool` in `manager.go`: the declared value is empty or matches `placeholder`.
`waiting` returns the first header that is `Required`, `asked` and has no kept value; `needsKey` reports a header
that is `Required` and `asked`. `Secret` is no longer read by either. Every value the owner gives goes to the store of
secrets as today.

`Key` loses the branch of a value without a placeholder, and `fill` its second result: a header that waits always
has a place for the key.

### D-2. The server is given the kept values and the constants

A method `(*Manager).headers(ctx, c Connector) (map[string]string, error)`: the kept values of `connector/<name>`,
and, for every header of `c` that is `Required` and not `asked`, its declared value. `finish`, the refresh and
`Provider`'s call pass its result as `mcp.Server.Headers`; `waiting` and `Key` go on reading the kept values alone.

### D-3. The text of a failure is stated as it is

The code is unchanged: the method the SDK names tells the owner what failed. The test of that scenario compares the
whole text.

## Risks / Trade-offs

- A server that declares a required header it does not need, with no value → the owner is asked for it once; the
  owner removes the connector instead.
