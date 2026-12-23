## MODIFIED Requirements

### Requirement: The port tools
`tools.Provider` SHALL have `List`, the tools it offers, each with its `Call`, and `Call`, the call of a tool by its
name: a name it does not offer SHALL return `tools.UnknownTool(name)` and no error, and an error SHALL mean a
failure of the core. Every provider of the working code SHALL be a `tools.ProviderFunc`, the one place a name
becomes a tool. `Tool.Schema()` SHALL give `tools.EmptySchema` for a schema not named, and `tools.Arguments` an
empty object for a blank text.

#### Scenario: Pipeline: Every provider answers an unknown name with one result
- **WHEN** the contract suite of the tools port calls a name the provider does not offer
- **THEN** the result is `tools.UnknownTool` of that name, an error result, and the call returns no error

#### Scenario: Pipeline: Every listed tool carries its call
- **WHEN** the contract suite of the tools port lists a provider
- **THEN** every tool of the list has its `Call`

#### Scenario: Pipeline: A tool found once is called without being found again
- **GIVEN** the discovery over the gate's tools of a step over a provider that offers the deferred tool `a_x`, and
  the provider of the connectors' manager over a store that keeps the tool `z` of the connector `a`
- **WHEN** `tool_call` is called with the name `a_x`, and `a_z` is called on the manager's provider
- **THEN** `a_x` ran once after one list of the provider under the gate, and `a_z` reached its server after one list
  of the connectors of the store

### Requirement: The value of a tool
`tools.Tool` SHALL hold its name, description, input schema, its marks `Consequences` and `Deferred`, its `Group`,
its `Call`, which runs it with the arguments of a call,
and its `Card`, absent for a tool without a card, which gives for a call the text the owner approves, the arguments
the approved call runs with, or the refusal of a call that is not asked. `tools.Result` SHALL hold its content and
whether it is an error.

#### Scenario: Pipeline: A refusal of a card is told apart from its text
- **WHEN** the card of a tool with consequences returns a refusal for a call
- **THEN** the gate answers the model with the refusal as an error result, and asks the owner nothing
