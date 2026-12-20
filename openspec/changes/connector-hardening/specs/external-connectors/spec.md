## MODIFIED Requirements

### Requirement: Duq lists, refreshes and removes what is connected

The model SHALL be given tools that list the connected servers with their tools and states, read a server's tools
again, and remove a server. A refresh SHALL keep the state of an unchanged tool, keep `off` a tool that is `off`,
changed or gone, set a new or other changed one to `asks`, and name what is new, changed and gone. Removing SHALL be
a tool with consequences and SHALL delete the server, its tools and its secret.

#### Scenario: Duq removes a server on the owner's word
- **GIVEN** `context7` connected on production
- **WHEN** the owner tells Duq to disconnect Context7 and approves the card of `connectors_remove`
- **THEN** Duq answers that it is removed, and `/connectors` answers `No MCP server is connected.`

#### Scenario: Pipeline: A refresh keeps what did not change and asks for what did
- **GIVEN** a connector with the tools `a`, `b` and `c`, all `free`, whose server now has `a` unchanged, `b` with
  another description, and a new `d`
- **WHEN** `connectors_refresh` is called for it
- **THEN** `a` is `free`, `b` and `d` are `asks`, `c` is gone, and the text is `<title>: new d; changed b; gone c.`

#### Scenario: Pipeline: Removing deletes the server, its tools and its secret
- **GIVEN** a connector `a` with a tool and the secret `connector/a`
- **WHEN** `connectors_remove` is called for `a`
- **THEN** the store holds no connector `a`, the secret is gone, and the text is `<title> is removed.`
