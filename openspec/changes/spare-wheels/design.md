## Structure

- `internal/toolschema` gains `For[T](edits ...func(*jsonschema.Schema)) (json.RawMessage, error)`: `jsonschema.For[T]` of
  `github.com/google/jsonschema-go/jsonschema` v0.4.3, with `ForOptions.TypeSchemas` mapping `[]string` to an array
  of strings and `json.RawMessage` to an object, then each edit, marshalled. Read in the module cache:
  `jsonschema/infer.go` (`For`, `ForOptions`, the `jsonschema` tag as the description, a field without `omitempty`
  required, a struct's `additionalProperties` false, a slice `["null","array"]` unless `TypeSchemas` says otherwise)
  and `jsonschema/schema.go` (`MinLength`, `Enum`, `Ptr`, `MarshalJSON`).
- `internal/connectors/manager` and `internal/discovery` import `github.com/google/jsonschema-go/jsonschema` for the
  edits; `.golangci.yaml` adds it to the strict import lists of `connectors-manager` and `discovery`.
- `internal/api` imports `github.com/felixge/httpsnoop` v1.1.0; `.golangci.yaml` adds it to the strict list of `api`;
  `go mod tidy` moves it to the direct requirements. Read in the module cache: `wrap_generated.go` (`Wrap`, `Hooks`,
  a `Write` hook also taking `WriteString`).

## Decisions

- **D-1** The argument structs carry each property's description in a `jsonschema:"…"` tag, and `omitempty` on a
  property that is not required (`query` of `connectors_search`, `tools` of `connectors_set_tools`, `arguments` of
  `tool_call`). What the library has no tag for is an edit after `For`: `minLength` 1 on `connector` and `server`,
  the states of a tool as the `enum` of `state`, and, for the discovery's tools, no `additionalProperties` (their
  schemas never had it). `connectors_list` loses its empty `"properties":{}`: `For` leaves an object without fields
  without it, and both name no property.
- **D-2** No error is dropped. `toolschema.For` returns the error of `jsonschema.For` and of `json.Marshal`.
  `manager.NewProvider` builds the five schemas first and returns `(*Provider, error)`, their errors joined.
  `discovery.New(limits)` builds the three schemas once and returns `(Discovery, error)`; `Discovery.Of(inner)`
  gives the provider of a turn, so `agent.Parts.Tools` takes `Of`. `cmd/duq` builds both at start and ends with
  their error. `toolschema.Check` no longer drops the error of `json.Unmarshal` of the arguments: arguments that are
  not JSON are the reason `the arguments are not JSON: <error>`. The `//nolint:errcheck` of the dropped errors in
  these files are deleted, and so is `setToolsSchema` with its dropped `Marshal` error.
- **D-3** `discovery.Provider.Call` reads the arguments of `tool_describe` and `tool_call` into the one struct of
  `tool_call`; `search` reads its own struct of `tool_search`.
- **D-4** `withRequestID` wraps the writer by `httpsnoop.Wrap` with hooks of `WriteHeader`, `Write`, `Flush` and
  `ReadFrom`, each first writing the `http request` line once, for the status the response goes out with (200 for
  a write, a flush or a read before any `WriteHeader`), except for the quiet route answered with 200; `Write` logs a
  failed write. The type `recorder` and its `Unwrap` are deleted.
- **D-5** `AGENTS.md`: the row of `internal/toolschema` names `For` beside `Check`. The row of
  `internal/channel/telegram` already names no goldmark and no `markdown.go`, and `go.mod` requires no goldmark:
  neither changes.
