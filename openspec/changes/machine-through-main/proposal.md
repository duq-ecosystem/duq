## Why

A composition root reaches the machine by name, not through what `main` gives it. Five findings of the audit of
2026-12-22 have this one origin:

- **F13.** `cmd/duq-node` names `dialCore`, `host.Installation{}.Switch` and `host.Readiness(...).Ready` in the
  function that runs the node; its `program` holds the revision, the environment and two streams, and nothing of the
  machine. `cmd/duq` has the struct `outside` for this, and `AGENTS.md` says of both programs that `main` calls one
  function, given all the program takes of the machine.
- **F184.** `cmd/duq` builds the installer's stack and machine on the real Docker Compose whatever its `outside`
  holds, so a unit test of `duq install` runs `docker compose ls`.
- **F91.** `internal/node/host` joins what is decided without the machine, the unit's text and the path of the
  program `duq` beside the node's own, to `os.Executable` and `os/exec` in the same functions. A unit test starts no
  program, so no test ran either.
- **F185.** The guard of the connectors' dialer is tested through the real transport: eleven dials, four of them of
  IPv6, each of which makes a socket before the guard is asked.
- **F15.** The transport of the connectors is a literal `http.Transport`: its bounds of an idle connection and of a
  TLS handshake are zero, which mean never.

The audit's repairs of F184 (move the test to `test/compose`, or test the install directory through another
command) are not taken: they go around the origin and leave the next unit test of `duq install` in the same place.

## What Changes

- **The node has an `outside`.** `cmd/duq-node/outside.go` holds the struct `outside`, which `main` fills: the dial
  of the core and the path of the program, the two things the node took of the machine without being given them.
  The adapters of `internal/node/host` stay named by the composition root, which gives them their values.
- **The path of the program is read once and given.** `duq-node` reads it when it starts, for both of its commands.
  `host.Installation` is the directory of an installation: the node gives it the directory of its own program, its
  links resolved. `host.InstallUnit` takes the executable of the unit. A node whose program has no path ends at its
  start with that error; before, it ended each switch with it.
- **The core's `outside` gives the installer's stack and machine.** `duq install`, `duq switch` and `duq deploy`
  describe them (`compose.Stack`, `compose.Machine`) and `outside` returns what runs them: the described values
  themselves in `realOutside()`, a stack that starts nothing in a unit test.
- **The transport of the connectors is the standard library's.** A clone of `http.DefaultTransport` whose dialer is
  the guarded one and which has no proxy: a proxy of the environment would be dialled in place of the address the
  guard checks, and the environment is read in `main.go` alone.
- The test of the guard asks the guard, with the network and the address a dialer gives it, and makes no socket.
- Removed: the two calls of `os.Executable` in `internal/node/host`; the literal transport; the test that dialled.

What the owner observes does not change.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `foundation`: what `cmd/duq/outside.go` names; what the node takes of the machine.
- `node-link`: what `internal/node/host` holds.

## Requirements of open changes this change builds on

`ports-true` (merged, not archived) is archived before this change.

| Capability | Requirement | Latest text in |
|---|---|---|
| `node-link` | `The package internal/node/host is the node's side of the machine` | `ports-true` (ADDED) |

`foundation`, `What is outside the process is opened in one file` is written from `openspec/specs/`; no open change
modifies it.

## What is stored

Nothing. No table, no column, no secret, no variable.

## What is deliberately absent

- A test in `test/integration` that runs `Installation.Switch` against a program it places in a directory. The
  switch is three lines over `os/exec` once its directory is given; it is verified on the production installation.
- A test of `systemctl`: `InstallUnit` is verified by `test/compose` and on the production installation, as before.
- A field of `outside` for the switch, the readiness or the unit: each would forward to its adapter of
  `internal/node/host` and hold nothing `main` must give.
- A bound of the dial of the connectors' transport of its own: a call of a connector is bounded by
  `DUQ_CONNECTORS_TIMEOUT`, as before.
- A proxy for the connectors.
- A change of the unit's text.

## Impact

Code: `cmd/duq-node` (`outside.go`, `main.go`, `node.go`), `internal/node/host` (`installation.go`, `unit.go`),
`cmd/duq` (`outside.go`, and the lines of `install.go`, `switch.go` and `deploy.go` that name the stack and the
machine).
Configuration: none. Dependencies: none. Migrations: none. Documents: `AGENTS.md` (the rows of `cmd/duq`,
`cmd/duq-node` and `internal/node/host`).
