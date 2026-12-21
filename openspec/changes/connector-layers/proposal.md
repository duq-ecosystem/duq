## Why

The owner asked to bring the project to full conformance with SOLID and clean architecture. An independent reading of
`internal/connectors` found that one package holds the ports of the connectors, the application that uses them and
the handler of an HTTP callback, so every adapter of a port imports the application; that the store of connectors is
one interface of seven methods, kept by a `nolint` past rule `A-4`; that a value of a port carries a lock and two
closures of the application; and that several rules are written two or three times.

## What Changes

- `internal/connectors` becomes the port package: the interfaces of the stores, of the servers and of the registry,
  the values they carry, their errors. It imports the standard library and the tools port only.
- The application of the connectors (the manager, the tools' provider, the sign-ins, the commands, the catalogue, the
  vault, the texts, the shipped list) moves to `internal/connectors/manager`, which the adapters do not import.
- The callback of a sign-in is parsed and answered by `internal/api`, the inbound HTTP adapter; the sign-ins are given
  what the authorization server sent by two methods, through an interface `internal/api` declares.
- The store of connectors is two interfaces, of the connectors (four methods) and of their tools (three).
- The kept sign-in of a server is reached by an interface of the port, `Grants`; the lock of a renewal is the
  application's own.
- Written once: the names of the two transports; "no tool named means every tool"; the headers the owner must fill.
  The provider asks the manager for the kept tools and for a call of one, and answers an unknown tool as every
  provider of tools does. Two names used inside their package only stop being exported.
- One thing the owner observes changes: asked to set tools of a server that is not connected, Duq refuses on the
  card, before an approval, with the text it gave after the approval. Nothing else changes.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `architecture`: the ports of the connectors and their application are two packages; the callback of a sign-in is
  the HTTP adapter's.

## Impact

Code: `internal/connectors` and every package under it, the new `internal/connectors/manager`, `internal/api`,
`internal/secrets/postgres` (one name unexported), `cmd/duq` (the imports and the constructors), `.golangci.yaml`,
`AGENTS.md`, `docs/architecture.md` (A-2, A-3 where they speak of the connectors, the discovery and the MCP SDK).
Stored: nothing new; the tables `connectors`, `connector_tools` and the rows `connector/<name>`, `oauth/<name>` keep
their form. Dependencies: none. Absent on purpose: a change of a text, of a tool, of a command, of a page the
browser is shown, of the check of a managing tool's arguments (its texts are requirements of `external-connectors`).
