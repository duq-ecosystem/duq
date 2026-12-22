## MODIFIED Requirements

### Requirement: Duq lists, refreshes and removes what is connected

The model SHALL be given tools that list the connected servers with their tools and states, read a server's tools
again, and remove a server. A refresh SHALL keep the state of an unchanged tool, set a new or changed one to `asks`
and name what is new, changed and gone, then, on a line `Left out:`, the tools it left out when there are any.
Removing SHALL be a tool with consequences and SHALL delete the server, its tools and its secret.

#### Scenario: Duq removes a server on the owner's word
- **GIVEN** `context7` connected on production
- **WHEN** the owner tells Duq to disconnect Context7 and approves the card of `connectors_remove`
- **THEN** Duq answers that it is removed, and `/connectors` answers `No MCP server is connected.`

#### Scenario: Pipeline: A refresh keeps what did not change and asks for what did
- **GIVEN** a connector with the tools `a`, `b` and `c`, all `free`, whose server now has `a` unchanged, `b` with
  another description, and a new `d`
- **WHEN** `connectors_refresh` is called for it
- **THEN** `a` is `free`, `b` and `d` are `asks`, `c` is gone, and the text is `<title>: new d; changed b; gone c.`

#### Scenario: Pipeline: A refresh names the tools it left out
- **GIVEN** a connected connector with the tools `x` and `y`, whose server now lists `y` with a description longer
  than `DUQ_CONNECTORS_TEXT_LIMIT`
- **WHEN** it is refreshed
- **THEN** the text is `<title>: new none; changed none; gone y.` and the line `Left out: y`

#### Scenario: Pipeline: Removing deletes the server, its tools and its secret
- **GIVEN** a connector `a` with a tool and the secret `connector/a`
- **WHEN** `connectors_remove` is called for `a`
- **THEN** the store holds no connector `a`, the secret is gone, and the text is `<title> is removed.`

## ADDED Requirements

### Requirement: A refresh reads the server of a connected connector only

A refresh of a kept connector that is not connected SHALL ask its server nothing, keep nothing, and answer
`<title> is not refreshed: <state>.`, the state being what `/connectors` says of it: `waits for a key`,
`waits for a sign-in` or `not connected`.

#### Scenario: Pipeline: A refresh of a connector that is not connected asks its server nothing
- **GIVEN** a kept connector titled `Srv` that waits for a key, one that waits for a sign-in and one that waits for
  neither, none connected, the server of each listing the tool `x` to anybody
- **WHEN** each is refreshed
- **THEN** the texts are `Srv is not refreshed: waits for a key.`, `Srv is not refreshed: waits for a sign-in.` and
  `Srv is not refreshed: not connected.`, no server is asked, and each connector is kept without a tool, not
  connected
