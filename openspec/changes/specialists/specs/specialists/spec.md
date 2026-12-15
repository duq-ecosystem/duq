## ADDED Requirements

### Requirement: Every domain is reached through one interface
The node SHALL reach every domain in one way: the tool `run` of the domain's runner, a Model Context Protocol tool
server, with the argument `task`; the text result, or the tool error, goes to the lead. For a domain without its own
`runner` the node SHALL serve that runner itself, at `/domains/<name>` of its tool server, under the node's secret:
its `run` runs one turn of the specialist as the requirement "A specialist works in a context of its own" says.

#### Scenario: Standard runner serves a domain made of files
- **WHEN** the owner sends `!run alpha one` (the engine double calls the tool `run` at `/domains/alpha` of the node's
  tool server with the node's secret)
- **THEN** the answer is `ran: echo: one`

#### Scenario: Standard runner reports the specialist's failed turn
- **WHEN** the owner sends `!run alpha !fail`
- **THEN** the answer starts with `run failed: `

#### Scenario: Standard runner refuses a request without the secret
- **GIVEN** a running node whose tool server address the test has read from the node's `tools listening` log line
- **WHEN** a client sends an MCP `initialize` request to `/domains/alpha` of that address without an `Authorization`
  header
- **THEN** the response status is 401

#### Scenario: Domain with its own runner has no standard runner
- **WHEN** the owner sends `!run remote one`
- **THEN** the answer is `run status: 404`

#### Scenario: Delegation to a domain made of files goes through its runner
- **WHEN** the owner sends `!delegate alpha one`
- **THEN** the answer is `delegated: echo: one`
- **AND** the node's log has the line `run done` with `domain` equal to `alpha` before the line `delegation done`
