## ADDED Requirements

### Requirement: Shared protocol module for native engine

`internal/engine/native` SHALL delegate OpenAI-compatible Chat Completions SSE stream parsing, tool-call delta merging, wire structs, and HTTP status classification to `github.com/duq-ecosystem/engine/native`, keeping only Duq's dialog/tools mapping and step policy in `duq`.

#### Scenario: Pipeline: native engine tests pass using shared github.com/duq-ecosystem/engine/native

- **WHEN** `go test ./internal/engine/native/...` runs
- **THEN** all streaming, usage, media-rejection, and contract tests pass without a local `stream.go` SSE parser
