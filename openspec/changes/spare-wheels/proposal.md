## Why

Two places write by hand what a library already in `go.mod` gives: the input schemas of the managing tools of the
connectors and of the discovery's three tools are JSON strings written beside the structs their arguments are read
into, so the two can drift apart; and the identifier of a request wraps `http.ResponseWriter` in a type of its own,
which hides the writer's other interfaces (`http.Flusher` among them).

## What Changes

- The input schema of each managing tool of the connectors and of `tool_search`, `tool_describe` and `tool_call` is
  built from the struct of its arguments by `jsonschema.For`; the schema the model is listed stays the same.
- No error of building or checking a tool's schema is dropped: a schema that cannot be built ends the core at its
  start (the manager's `NewProvider` and the discovery's `New` return the error), and a call whose arguments are not
  JSON is answered with that reason.
- The identifier of a request wraps the response writer by `httpsnoop.Wrap`, which keeps the writer's other
  interfaces; the `http request` line and the failed-write line stay as they are.
- The row of `internal/toolschema` in `AGENTS.md` names `For`.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `architecture`: what a library already in `go.mod` gives is not written again.

## Impact

Code: `internal/toolschema`, `internal/connectors/manager/provider.go`, `internal/discovery/discovery.go`,
`internal/api/api.go`, `cmd/duq/core.go`, `.golangci.yaml` (the import rules of the manager and the discovery), `AGENTS.md`.
Stored: nothing.
Dependencies: `github.com/google/jsonschema-go/jsonschema`, already direct; `github.com/felixge/httpsnoop`, today
indirect, becomes direct. No new module.
Deliberately absent: the other findings of the same review, which need a new dependency (`openai-go`, `renameio`,
`qrterminal`) and the owner's decision.
