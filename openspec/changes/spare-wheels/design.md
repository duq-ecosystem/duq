## Structure

- `internal/toolschema` gains `For[T](edits ...func(*jsonschema.Schema)) json.RawMessage`: `jsonschema.For[T]` of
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
- **D-2** `For` fails only for a type JSON Schema has no type for (a function, a channel, a map not keyed by
  strings) or a cycle, and `Marshal` of a schema only for its `Extra`: the arguments are fixed structs of strings,
  so `toolschema.For` drops both errors with the reason given, as `setToolsSchema` did for `Marshal`, and the
  tests of the listed schemas show every schema built. The provider of the manager is built without an error, and
  `panic` is forbidden outside `main`.
- **D-3** `discovery.Provider.Call` reads the arguments of `tool_describe` and `tool_call` into the one struct of
  `tool_call`; `search` reads its own struct of `tool_search`.
- **D-4** `withRequestID` wraps the writer by `httpsnoop.Wrap` with hooks of `WriteHeader`, `Write`, `Flush` and
  `ReadFrom`, each first writing the `http request` line once, for the status the response goes out with (200 for
  a write, a flush or a read before any `WriteHeader`), except for the quiet route answered with 200; `Write` logs a
  failed write. The type `recorder` and its `Unwrap` are deleted.
- **D-5** `AGENTS.md`: the Telegram adapter sends an answer as the Markdown of rich messages, which Telegram parses;
  the adapter makes its line breaks hard (`hardBreaks`), cuts it at the rich message's limit in UTF-16 units,
  keeping a cut fenced code block fenced on both sides (`cut.go`), and closes the marks a draft left open
  (`draft.go`). `go.mod` requires no goldmark: nothing to tidy.
