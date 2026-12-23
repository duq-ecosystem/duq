## MODIFIED Requirements

### Requirement: The port tools.Provider as the discovery wraps it

`internal/discovery` SHALL declare no port: `New` takes its `Limits`, and `Of` wraps a `tools.Provider` and returns
one, whose `List` returns the error of the wrapped `List`. A tool that is not deferred SHALL be offered with its own
`Call`, and `tool_call` SHALL run the `Call` of the tool it found in that list. A deferred tool SHALL be offered
under no name of its own: a call that names it itself is a call of a tool the provider does not offer.

#### Scenario: Pipeline: The discovery keeps the contract of a tools provider
- **WHEN** the contract suite of `toolstest` runs against the discovery over the provider in memory
- **THEN** every case passes

#### Scenario: Pipeline: A deferred tool called by its own name is not offered
- **GIVEN** the deferred tool `a_x` whose schema requires the string `q`
- **WHEN** `a_x` is called with `{"q":"w"}`
- **THEN** the result is `tools.UnknownTool` of `a_x`, and `a_x` has not run

## REMOVED Requirements

### Requirement: A found tool called by its own name is checked as through tool_call

**Reason**: It was a second path to a deferred tool beside `tool_call`, needed only because the discovery passed
every name it did not know to the provider it wraps. No engine makes such a call: each calls only a tool it was
listed.
**Migration**: `The port tools.Provider as the discovery wraps it`: a deferred tool is called through `tool_call`
alone, and a call of its own name is the result of an unknown tool.
