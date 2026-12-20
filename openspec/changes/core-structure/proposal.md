## Why

A review of the whole repository against `docs/architecture.md` and the Boundaries of `AGENTS.md` found places where
the code works but its structure breaks the project's own rules. Each is a defect of structure, fixed here at its
origin; no behaviour the owner observes changes.

1. `internal/agent` names the commands of the core (`engine`, `connect`, `connectors`, `key`) in `accept`, holds the
   engines and the connectors as fields, and builds the engine menu itself. A new command edits the application.
2. `agent.New` takes eleven positional parameters and replaces a missing gate by `approval.NewGate(nil)`;
   `approval.Gate` then checks `inner == nil` in three methods. That is a silent default (`AGENTS.md`, Never).
3. The port package `internal/engine` holds `Prompt` and the XML of a conversation's history, which only the two
   adapters of a vendor's CLI use. A port holds interfaces and their value types (`A-2`).
4. `internal/engine/claude` and `internal/engine/antigravity` each carry the same code that creates the MCP bridge
   on first use, offers a step's tools through it and takes the recorded parts, with `bridge == nil` checks.
5. `cmd/duq` holds more than composition: the engine's credentials over the store of secrets
   (`credentials.go`), and the HTTP handlers of the health check, the node lookup and the public address
   (`http.go`, `lookup.go`, `public.go`).

## What Changes

- The agent takes its commands as values of one interface and knows none by name; the engine command becomes one
  such value in a package of its own; the connectors' command becomes another.
- The agent is built from one struct of its parts and refuses to be built without one of them; the gate takes a
  provider always.
- The history text of a CLI adapter moves out of the port into a package beside `mcpbridge`.
- The MCP bridge offers a step's tools by one function and is created with the adapter.
- The engine's credentials over the store of secrets become an adapter package; the core's HTTP handlers become an
  inbound adapter package.
- `docs/architecture.md` (`A-2`, `A-3`), `.golangci.yaml` and `AGENTS.md` state the new packages and their imports.

Stored: nothing new; no table, variable, dependency, timer or text changes.

Deliberately absent:

- The texts told to the owner are not gathered here: `client-interface` makes the actions return values and owns
  that.
- `engine.Config` stays one value for every adapter: the composition root builds an adapter by its name and gives
  each the same parts; an adapter reads the fields it uses.
- The flags of `agent.turn` stay: each is one fact of the journal (a turn may finish without having started), not a
  linear state.
- `internal/connectors` is restructured by `connector-hardening`, not here.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `architecture`: gains the requirements that a command of the core is a registered value, that the application is
  built only from all its parts, and that the import rules hold for the new packages.

## Impact

- `internal/agent` (`agent.go`, `engine.go` removed, `connect.go`, `command.go` new), new `internal/commands/engine`,
  `internal/approval`, `internal/engine` (`Prompt` leaves), new `internal/engine/transcript`,
  `internal/engine/mcpbridge`, `internal/engine/claude`, `internal/engine/antigravity`, new
  `internal/credentials/store`, new `internal/api`, `cmd/duq`, `internal/connectors` (`command.go`: the three
  commands as values), their tests, `.golangci.yaml`, `docs/architecture.md`, `AGENTS.md`.
- Ordered after `connector-hardening` (shared files `internal/approval`, `cmd/duq/core.go`) and before
  `client-interface`, which moves the engine's actions and is rebased onto the commands of this change.
