## Why

`internal/install` holds the use cases install, switch and deploy, and is called a "composition helper". It runs
`docker compose` and a shell itself, imports both adapter registries (and through them telego, the ACP SDK, a pty
and the MCP SDK), takes its screen from an interface declared beside the screen's implementation, and builds a
concrete screen in the switch. The use cases of a channel's credential, a node's key and the sign-in loop are
written in `cmd/duq`. The fact "this engine has a runtime" is turned into a service, a profile and an installation
at four places of the installer. The public address and whether Duq serves it are two questions that fill each
other's cache, so their answers depend on the order they are asked in. The core validates its configuration with a
function of the installer.

## What Changes

- `internal/install` is an application: it declares the ports `Screen` (with `Pairing`, `SignIn`, `Question`,
  `Option`, `Check`) and `Stack`, and imports no adapter, no registry, `os/exec` nor `net/http`.
- `internal/install/screen` implements `Screen`; the new `internal/install/compose` implements `Stack` on Docker
  Compose. `cmd/duq` builds both and gives the installer the lookups of the engine and channel adapters.
- The use cases of `duq credential`, `duq node` and the sign-in loop of `duq login` move from `cmd/duq` into the
  new application package `internal/provision`; `cmd/duq` wires them.
- One function of the installer turns an engine adapter into where it runs.
- The public address and its edge are answered by one function.
- The check of a public address is the package `internal/publicaddress`, used by the core and the installer.
- A-2 and A-3 name the installer an application; the linter holds its imports.
- No text the owner reads, no question, no variable and no command of the stack changes.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `architecture`: the installer is an application with ports.

## Impact

Code: `internal/install`, `internal/install/screen`, `internal/install/compose` (new), `internal/provision` (new),
`internal/publicaddress` (new), `cmd/duq`, `.golangci.yaml`, `docs/architecture.md`, `AGENTS.md`. Stored: nothing.
Dependencies: none. Absent on purpose: `compose-go`'s dotenv in place of the reader of `.env` (the installer writes
that file itself, and the module brings logrus, mapstructure and a YAML library for ten lines); a shared type for
the health answer the deployment reads (the deployment reads the core over HTTP as a program outside it).
