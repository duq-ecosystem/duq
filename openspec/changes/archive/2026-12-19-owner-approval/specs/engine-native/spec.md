## MODIFIED Requirements

### Requirement: The native engine calls a model by API
The `native` adapter SHALL call `POST <URL>/chat/completions` with the bearer key, model, system text, summary, context
messages, and function definitions from `Request.Tools`. On `tool_calls`, it SHALL invoke `Request.Tools.Call` in order,
append the tool exchange, and repeat until `stop`, summing usage and recording tool parts in `Reply.Message` (or failing
with `the model tried to use a tool; tools are not available yet.` when no tools were offered).

#### Scenario: Core answers through the native engine
- **GIVEN** a running core with the engine `native`, signed in with a key the provider accepts
- **WHEN** the owner sends `hello`
- **THEN** the owner receives the model's answer
- **AND** the data of `model.replied` holds the token counts the provider reported and an empty session

#### Scenario: Native engine names the model of the configuration
- **GIVEN** a running core with the engine `native`
- **WHEN** the owner sends a message
- **THEN** the request to the provider names the model `models.json` names for the level `default` of `native`

#### Scenario: Pipeline: Native engine executes tool calls through the request's provider and sums usage
- **GIVEN** the `native` engine with a transport whose first stream returns `finish_reason: "tool_calls"` for
  `read_note({"path":"a.md"})` with usage `(100, 20, cached 50)` and whose second stream receives the tool result and
  returns `"Done."` with usage `(140, 10, cached 100)`
- **WHEN** `Step` runs with `Request.Tools` offering `read_note`
- **THEN** `read_note` is called once with `{"path":"a.md"}`, the returned reply holds the tool call, the tool result
  and the text `"Done."`, and its usage is `(240, 30, cached 150)`
