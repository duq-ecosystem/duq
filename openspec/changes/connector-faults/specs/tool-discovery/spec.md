## ADDED Requirements

### Requirement: A found tool called by its own name is checked as through tool_call

A call that names a deferred tool itself, not through `tool_call`, SHALL be checked against the tool's input schema
as `tool_call` checks it: arguments that do not fit are answered with the error result `<name>: <reason>` and call
nothing, a schema Duq cannot read is answered as `tool_call` answers it, and arguments that fit reach the tool,
through the approval gate as that tool.

#### Scenario: Pipeline: A found tool called by its own name with arguments that do not fit calls nothing
- **GIVEN** the deferred tool `a_x` whose schema requires the string `q`
- **WHEN** `a_x` is called with `{"q":1}`
- **THEN** the result is an error that begins with `a_x: `, and `a_x` has not run

#### Scenario: Pipeline: A found tool called by its own name with arguments that fit runs
- **GIVEN** the deferred tool `a_x` whose schema requires the string `q`
- **WHEN** `a_x` is called with `{"q":"w"}`
- **THEN** `a_x` is called with `{"q":"w"}`, and the result is the tool's own

## MODIFIED Requirements

### Requirement: The port tools.Provider as the discovery wraps it

`internal/discovery` SHALL declare no port: `New` takes its `Limits`, the most tools of a search and the most bytes
of the listing, and `Of` wraps a `tools.Provider` and returns one. `List` returns the error of the wrapped `List`.
`Call` of a name that is neither one of the three tools nor a deferred tool SHALL be passed to the wrapped provider
unchanged, and `tool_call` SHALL call the wrapped provider under the found tool's own name; an error the wrapped
provider returns is returned as it is.

#### Scenario: Pipeline: The discovery keeps the contract of a tools provider
- **WHEN** the contract suite of `toolstest` runs against the discovery over the provider in memory
- **THEN** every case passes
