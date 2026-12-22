## Why

Duq reaches outside systems by two protocols, MCP and A2A (`A-17`), and the documents name what the owner connects
by its protocol: "an MCP server", "the MCP connectors". The owner does not choose a protocol; the owner connects a
system and Duq uses it. The project owner decided that both protocols are one entity for the user, the connector,
as a connector is in Claude. The architecture does not define that entity yet, so every later change would have to
decide again what the word means.

## What Changes

- `docs/architecture.md` gets a section `Entities`, placed before `Rules`, with its first entry:
  - **Connector**: a system outside Duq that the owner connected and that Duq uses when the model decides to. Duq
    reaches a connector by MCP or by A2A; the protocol is a property of the connector, kept with it, and not a kind
    the owner chooses between. Every connector is in one list, is connected, listed, refreshed and removed by the
    same actions, and its calls pass the same approval gate (`A-12`).
- `A-17` names the entity: MCP and A2A are the two protocols of a connector, MCP for a tool that acts at once, A2A
  for a task handed to a system with its own agents. Nothing else of the rule changes.
- `docs/capabilities.md`: the sentence above the table calls the feature "the connectors" and says that its four
  parts connect MCP servers.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

None. No requirement changes: a connector reached by MCP behaves as `external-connectors`, `connector-sign-in`,
`connector-hardening` and `tool-discovery` state. A connector reached by A2A does not exist yet; it enters through a
capability change of its own.

## Impact

- Documents: `docs/architecture.md`, `docs/capabilities.md`.
- Code, tests, configuration: none.
- Nothing new is stored. No dependency, process, table or mechanism is added.

## Deliberately absent

- No A2A client, no field for the protocol beyond the transport the table `connectors` already keeps, no change of
  a command or of a text the owner reads.
- No definition of the other entities (channel, engine, speech): each is defined by the change that decides it.
- No rename of a package, a table, a tool or a specification.
