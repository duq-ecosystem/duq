## Context

`DUQ_CONNECTORS_BODY_LIMIT` is given to three clients, each of which reads a body of an HTTP response: the client of
the servers (`internal/connectors/mcp`, in `headers.RoundTrip`), the client of the registry
(`internal/connectors/registry`, in `get`) and the client of the hub (`internal/connectors/hub`, in `Await`). Each
bounded the body itself and worded the outcome itself; the hub's worded nothing.

The MCP SDK does not keep the error of a body's read in the chain of the error a session ends with: it keeps its
text. So the client of the servers notes a read past the bound where it happens (`seen.note`,
`connector-error-kinds`), and that stays.

## Structure

No package, port, table, variable or library is added. `internal/connectors` imports `io` of the standard library
and nothing of the machine, as its rule of `A-3` asks.

| Name | What changes | Decision |
|---|---|---|
| `connectors.TooLargeError` | New: the error of a body past the bound, with the bound; replaces `ErrTooLarge` | D-1 |
| `connectors.Bounded` | New: the one reader of a bounded body | D-2 |
| `hub.Client.Await`, `registry.get` | Read the body through `Bounded`; own bound and text deleted | D-2 |
| `mcp.headers.RoundTrip`, `mcp.bounded` | The body is `Bounded`; `mcp.bounded` notes its error as the cause, and builds no text | D-2 |
| `manager.Manager.call` | The case of a response past the bound is deleted | D-3 |

## Decisions

- **D-1 One error with the bound in its text.** `TooLargeError{Limit}` says
  `the answer is longer than the <n> bytes Duq reads`. It is a comparable value, so
  `errors.Is(err, TooLargeError{Limit: n})` finds it, and `errors.AsType` gives the bound.

  *Rejected:* keeping the sentinel `ErrTooLarge` and wrapping it with the bound: the text is then two clauses of one
  fact again, which is the doubled line the servers' client had.

- **D-2 One reader, on `io` alone.** `Bounded(body, limit)` reads through `io.LimitedReader` of `limit + 1` bytes:
  once that reader is spent, the body held more than `limit` bytes, and that read and every later one return
  `TooLargeError`. A body of exactly `limit` bytes is read whole. `Close` is the body's.

  *Rejected:* `http.MaxBytesReader` inside `Bounded`: `internal/connectors` is a package of ports, which `A-3`
  forbids `net/http`. *Rejected:* a package of its own for the reader, to use `http.MaxBytesReader` there: a package
  and an import rule for one function. *Rejected:* the lines of the registry's client copied into the hub's: a third
  copy made exact.

- **D-3 A response past the bound is told as every failure of a call.** The manager's `call` tells a failure of a
  server as `<title> did not answer: <cause>` (`external-connectors`). The case that told this one cause without
  `did not answer: ` existed because the cause's text began with `answered with more than`; with D-1 the cause reads
  after `did not answer: ` as every other does.

## Risks

- A limit of the largest 64-bit integer makes `limit + 1` negative, and every body past the bound at its first
  read. `DUQ_CONNECTORS_BODY_LIMIT` is a count of bytes of one HTTP response; no installation sets it there.
