## MODIFIED Requirements

### Requirement: The model gets the context from the journal
For every model call the core SHALL give the engine Duq's system text, the latest summary when any, the unsummarised
messages in journal order, the latest post-compaction session when any, and the core's approval-gated `tools.Provider`.
The runtime SHALL get Duq's system text in place of its own, Duq's tools from the request when offered, each with its
name, description and input schema as offered at that call, and none of the runtime's built-in tools.

#### Scenario: Model is told the system text
- **WHEN** the owner sends `What is your name? Answer in one word.`
- **THEN** the answer contains `Duq`

#### Scenario: Model is offered no tools
- **WHEN** the owner asks Duq to run a command on its machine and no tool provider offers a command tool
- **THEN** no command runs, and the owner receives an answer or
  `Turn failed: the model tried to use a tool; tools are not available yet.`

#### Scenario: The model calls a tool by its schema at the first try
- **GIVEN** each engine in turn, and `context7` connected with its tools asking
- **WHEN** the owner tells Duq that the tools of Context7 may run without asking
- **THEN** the first approval card of `connectors_set_tools` carries the arguments `connector` and `state`

#### Scenario: The model learns of a tool offered during the conversation
- **GIVEN** each engine in turn, and no `deepwiki` connected
- **WHEN** the owner asks Duq to connect DeepWiki, approves the card, and then asks, without naming a tool, what a
  public GitHub repository is about according to DeepWiki
- **THEN** the owner receives the approval card of a tool named `deepwiki_…`, and no turn fails

#### Scenario: Pipeline: The Antigravity adapter asks the runtime for Duq's tools whole
- **WHEN** the adapter builds the `_meta` of a new session and of a loaded one
- **THEN** each is `{"antigravity":{"eagerMcpServers":["duq"]}}`

#### Scenario: Pipeline: The Antigravity adapter starts the runtime again for other tools
- **GIVEN** a runtime started with a system text, a bridge address and the tools `a` and `b`
- **WHEN** the next call offers the same, and then offers `a` with another description
- **THEN** the runtime is kept for the first and started again for the second
