## MODIFIED Requirements

### Requirement: The package internal/approval
`internal/approval` SHALL import the standard library and `internal/tools` only, and SHALL be imported only by
`cmd/duq`, `internal/agent`, and the tests of `internal/discovery`. `NewGate` SHALL wrap a `tools.Source`; `ForTurn`
SHALL return a `tools.Source` whose `List`, `Held`, and `Read` tools all pass through the gate; `ExecuteApproved`
SHALL resolve the tool through the single lookup on the source's groups.

#### Scenario: Pipeline: The import rules of the gate hold
- **WHEN** `golangci-lint run` runs in the pipeline
- **THEN** it passes, and a non-test file of `internal/approval` that imports another package of this module than
  `internal/tools`, or that calls `panic`, fails it

#### Scenario: Pipeline: An approved call of an unread group reads only that group
- **GIVEN** a gate wrapping a source with unread groups `a` and `b`
- **WHEN** `ExecuteApproved` runs `a_x`
- **THEN** only group `a` is read, `a_x` runs, and group `b` is not read
