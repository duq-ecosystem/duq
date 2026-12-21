## Why

The owner found every spec wrong on 21.12.2026: a spec states what is observed and says nothing of how the code is
built, so an implementer decided the packages and the ports by himself. The specs `install` and `node-link` also hold
requirements the code never met (a token in `.env`, a step `Database and bus`), requirements of a stack that is
gone (the bus, the stream `LinkService`), and scenarios that demand a test which shows nothing.

## What Changes

- `install`: three requirements are made exact, five are replaced, and fifteen are added that state how the
  capability is built: its packages with their imports, the ports `Screen`, `Stack`, `Machine` and `Core` and
  what each offers, what an installation stores, every variable and the libraries.
- `node-link`: three requirements are replaced (the tunnel in place of the stream, the port in place of the frames,
  the node port in place of the bus), and ten are added that state how it is built: the packages, the port `Nodes`,
  the service `NodeService`, the ports `Installation` and `Readiness`, what is stored, the variables and the libraries.
- The structure stated is the target that `install-app` and `node-tunnel` build, and where they leave a defect of
  structure, the right one: `design.md` lists those gaps, and `tasks.md` holds one task for each.
- No behaviour the owner observes is dropped. One is cut by the owner's decision of 21.12.2026: the pairing by the
  old owner variable `DUQ_TELEGRAM_OWNER_ID`.
- This change writes specs only. It adds no check to the pipeline, no gate and no key.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `install`: its requirements state how the installer is built, and five that the code never met or that demanded
  an empty test are replaced.
- `node-link`: its requirements state how the link and the node are built, on the tunnel.

## Impact

Specs: `openspec/specs/install`, `openspec/specs/node-link`. Code, by the tasks of the gaps: `internal/install`,
`internal/install/screen`, `internal/install/compose`, `internal/provision`, `internal/node`, `cmd/duq-node`,
`cmd/duq` (what it builds), `internal/channel/adapter` (the check of a credential), `.golangci.yaml`. Stored: nothing new; no
table. Dependencies: none new (`github.com/jhump/grpctunnel` comes with `node-tunnel`;
`github.com/cenkalti/backoff/v5` is in `go.mod`). Absent on purpose: a copy of the DDL of `secrets` (the capability
`secrets` states it); requirements of
`GET /nodes/{name}`, of `duq deploy`'s argument and of the core's start, whose packages belong to other groups.
