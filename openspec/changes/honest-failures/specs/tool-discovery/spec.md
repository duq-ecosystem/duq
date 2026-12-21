## ADDED Requirements

### Requirement: A tool whose schema Duq cannot read is not called

`tool_call` of a tool whose input schema is not a JSON Schema Duq resolves SHALL answer with an error result that
names the tool and the cause, and SHALL NOT call the tool. `tool_search` SHALL score such a tool by its name and its
description, and SHALL NOT fail.

#### Scenario: Pipeline: A call of a tool with an unreadable schema is refused

- **WHEN** the model calls through `tool_call` a deferred tool whose schema does not resolve
- **THEN** the result is an error naming the tool, and the provider is not called

#### Scenario: Pipeline: A search passes a tool with an unreadable schema

- **WHEN** a deferred tool's schema has properties that are not an object, and the model searches
- **THEN** the search answers, and finds that tool by its name
