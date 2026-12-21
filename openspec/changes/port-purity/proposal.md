## Why

The owner asked for full conformance with clean architecture. A review found that the ports `engine` and `channel`,
which the application imports, also hold what only the composition root and the installer use: how an adapter is
built, configured, installed and signed in, with `net/http`, `os` and a terminal in their signatures. The linter
allows it, because every rule of an inner package allows the whole standard library.

## What Changes

- The port `internal/engine` holds what the application asks of an engine and nothing else: `Engine`, `Request`,
  `Reply`, `Message`, the errors. What an adapter declares to the composition root and the installer (`Adapter`,
  `Config`, `Setup`, `Dialogue`, `Terminal`, `Credentials`, `RefusalError`) is the package `internal/engine/adapter`.
- The port `internal/channel` holds what the application asks of a channel. What an adapter declares (`Adapter`,
  `Install`, `Credential`, `Texts`) is the package `internal/channel/adapter`.
- The block of a conversation's summary is built by the application, which assembles the context; `Request.Summary`
  carries the block, and `engine.Summary` is gone.
- The linter refuses `net`, `net/http`, `os`, `os/exec`, `database/sql` and `syscall` in the entities, the ports and
  the applications, and refuses an import of an engine adapter outside `internal/engine/registry`.
- Nothing the owner observes changes.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `architecture`: a port holds only what the application asks; the inner packages reach nothing of the machine.

## Impact

Code: `internal/engine`, the new `internal/engine/adapter`, the engine adapters, `internal/engine/registry`,
`internal/credentials/*`, `internal/channel`, the new `internal/channel/adapter`, `internal/channel/telegram`,
`internal/channel/registry`, `internal/agent`, `cmd/duq`, `internal/install`, `.golangci.yaml`, `AGENTS.md`,
`docs/architecture.md`. Stored: nothing. Dependencies: none. Absent on purpose, each a later change: the installer
and the node as applications with ports; the tool loop of the native adapter; record types apart from the values of
`dialog` and `connectors`; the texts the connectors' manager returns.
