## Why

One rule, "a body from outside is read up to `DUQ_CONNECTORS_BODY_LIMIT` bytes, and a longer one is named with the
bound", had three implementations, each with a text of its own.

- **The client of the hub cut the body silently.** `io.LimitReader` ended an outcome at the bound, so the JSON
  decoder said `unexpected EOF`: the owner read `the return of the sign-in failed: unexpected EOF`, and the cause,
  an outcome longer than Duq reads, was hidden.
- **The client of the registry** used `http.MaxBytesReader` and built
  `the registry answered with more than <n> bytes: the answer is longer than Duq reads`, which the manager tells
  after `The registry did not answer: `.
- **The client of the servers** used `http.MaxBytesReader` and built
  `answered with more than <n> bytes: the answer is longer than Duq reads`: the same fact said twice in one line.
  The manager had a case of its own for that one cause, to tell it after the title without `did not answer: `.

`AGENTS.md`: fix the place where the defect originates; each constant has exactly one source.

## What Changes

- `internal/connectors` holds the one reader of a bounded body, `Bounded`, and the one error of a body past the
  bound, `TooLargeError`, whose text names the bound: `the answer is longer than the <n> bytes Duq reads`. The three
  clients read a body through it.
- **BREAKING** (texts): a call of a tool whose response is past the bound is the error result
  `<title> did not answer: the answer is longer than the <n> bytes Duq reads`, as every other failure of a call is.
  A search of a registry whose answer is past the bound holds the line
  `The registry did not answer: the answer is longer than the <n> bytes Duq reads`. A sign-in whose outcome at the
  hub is past the bound ends with `the return of the sign-in failed: the answer is longer than the <n> bytes Duq
  reads`.
- Deleted: the sentinel `ErrTooLarge`; the `io.LimitReader` of the hub's client; the `http.MaxBytesError` block and
  the text of the registry's client; the text built in the body of the servers' client; the manager's case for a
  response past the bound.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `connector-hardening`: the error of a bounded answer, its text for a call, for the registry and for the hub.
- `external-connectors`: what the port `connectors.Servers` gives as the cause of a response past the bound.

## Requirements of open changes this change builds on

Three requirements this change modifies were last written by changes that are merged and not yet archived. Each is
taken here as that change left it, and only the lines of the bound differ; the sentence of `The errors of a bounded
answer` that a server which asks for a sign-in is the failure of the kind `Refused` is left to `The port
connectors.Servers`, which states it:

- `What a server sends is bounded` of `connector-hardening`, as `tool-result-content` wrote it.
- `The errors of a bounded answer` of `connector-hardening`, as `connector-error-kinds` wrote it.
- `The port connectors.Servers` of `external-connectors`, as `connector-error-kinds` wrote it.

This change is archived after both.

## Impact

Code: `internal/connectors/ports.go` (`Bounded`, `TooLargeError`), `internal/connectors/hub/client.go`,
`internal/connectors/registry/registry.go`, `internal/connectors/mcp/client.go`,
`internal/connectors/manager/provider.go`.

Stored: nothing.

Dependencies: none added, none removed.

Deliberately absent:

- No bound on the number of tools or of pages read of a server before `DUQ_CONNECTORS_TOOLS_LIMIT` is applied: the
  port `Servers.Tools` still reads every page. Giving the port the bound changes what the owner reads after
  `Left out:` for a server with more tools than the limit (every name, or that there were more), which the owner
  has not decided.
- No second limit, and no change of `DUQ_CONNECTORS_BODY_LIMIT`, `DUQ_CONNECTORS_RESULT_LIMIT` or
  `DUQ_CONNECTORS_TEXT_LIMIT`.
- No bound of a body anywhere else: the token endpoint of a sign-in is read by `golang.org/x/oauth2`, as before.
