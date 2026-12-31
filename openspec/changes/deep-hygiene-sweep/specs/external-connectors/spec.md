## MODIFIED Requirements

### Requirement: The manager is built of its ports and the shipped list
`internal/connectors/manager` SHALL offer `New`, given its ports, the curated catalog fetch, the sign-ins and its configuration; `NewProvider`, the `tools.Provider` of the managing tools and of the tools the connected servers list; `Commands`, the values of the port `command` for `connect`, `connectors` and `key`; and `Close`, which closes every held list.

#### Scenario: Pipeline: The provider of the connectors keeps the contract of a tools provider
- **WHEN** the contract suite of `toolstest` runs against the provider over the ports in memory
- **THEN** every case passes

#### Scenario: Pipeline: Closing the manager closes every held list
- **GIVEN** two connected connectors whose lists are held
- **WHEN** the manager is closed
- **THEN** both listings are closed

#### Scenario: The shipped servers are offered after the list became code
- **GIVEN** the production installation with the new version deployed
- **WHEN** the owner sends `/connect`, then `/connect deepwiki`
- **THEN** the first answer has the line of every shipped server that is not connected, of `context7`, `deepwiki`, `microsoft-learn`, `huggingface`, `cloudflare-docs` and `gitmcp`, and the second says that DeepWiki is connected and names its tools
