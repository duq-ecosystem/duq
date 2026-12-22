## MODIFIED Requirements

### Requirement: Arguments that are not JSON run nothing

`tool_call` and `tool_describe` whose arguments are not JSON SHALL be answered with the error result
`The arguments of <tool> are not JSON: <cause>`, and SHALL neither call a tool nor return an error of the core. A
tool whose schema cannot be read is the error `the schema of <name> cannot be read: <cause>`, as
`A schema Duq cannot read is an error of the core` requires.

#### Scenario: Pipeline: Arguments that are not JSON are named and call nothing
- **GIVEN** the deferred tool `a_x`
- **WHEN** `tool_call` is called with the arguments `{"name":`
- **THEN** the result is an error that begins with `The arguments of tool_call are not JSON: `, and `a_x` has not
  run

## ADDED Requirements

### Requirement: A schema Duq cannot read is an error of the core

`tool_call` of a deferred tool whose input schema is not a JSON Schema Duq resolves SHALL NOT call the tool, and
`tool_search` over a deferred tool whose schema it cannot read SHALL NOT score it as a tool without properties: each
SHALL return an error of the core that names the tool and the cause. Such a tool is left out where its definition is
read (`connector-hardening`).

#### Scenario: Pipeline: A call of a tool with an unreadable schema is refused

- **WHEN** the model calls through `tool_call` a deferred tool whose schema does not resolve
- **THEN** the call returns an error naming the tool and no result, and the provider is not called

#### Scenario: Pipeline: A search over a tool with an unreadable schema fails with its name

- **WHEN** a deferred tool's schema has properties that are not an object, and the model searches
- **THEN** the search returns an error naming that tool and no result

## REMOVED Requirements

### Requirement: A tool whose schema Duq cannot read is not called

**Reason**: It kept a tool Duq cannot call and let a search score it as a tool without properties: an error
replaced by an empty value.
**Migration**: `A schema Duq cannot read is an error of the core`; a kept tool with such a schema is left out by a
refresh of its connector.
