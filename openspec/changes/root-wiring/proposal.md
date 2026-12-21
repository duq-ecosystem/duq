## Why

The owner asked to bring the project to full conformance with SOLID and clean architecture. An independent reading of
`cmd/duq`, `cmd/duq-node` and `internal/install` found that where an engine's sign-in is kept is decided in three
places that disagree; that the pairing of the owner, a use of two ports, is written in the composition root; that the
installer reads the machine's environment and the default HTTP transport past what it is given; that several steps
are written twice; and that `A-2` and `A-3` of `docs/architecture.md` no longer say what the linter enforces.

## What Changes

- Where an engine's sign-in is kept is one function of `cmd/duq`: nowhere for an adapter without credentials, the
  file of the engine's directory for an adapter with a runtime, the store of secrets otherwise. `duq`, `duq login`
  and `duq engine` call it.
- The core opens its database and its store of secrets by the function the commands use.
- The pairing of the owner (the code, the wait for the person who sends it, the owner made) is the package
  `internal/pairing`, given the identity and the channel's pairing; `cmd/duq` keeps the flags, the screen and the
  wiring.
- `internal/install` and `internal/install/screen` take the environment and the HTTP transport they use from their
  options; neither calls `os.Environ` nor names `http.DefaultTransport` or `http.DefaultClient`. A helper that needs
  the installation's directory takes the directory, not all the options.
- Written once: the path of a runtime's executable and its check; the lookup of the engine adapter of a command; the
  run of a command with its name in the error; the command run in the core's service with a value on its input; the
  end of a command the owner interrupted. Whether the engine has a service of its own is asked of the adapter, not
  read back from a service's name.
- `A-2` and `A-3` of `docs/architecture.md` state the packages and the imports as the linter enforces them, and the
  linter's rule of the port packages covers `internal/secrets` and `internal/nodes`.
- Nothing the owner observes changes.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `architecture`: the composition roots hold wiring only; the installer reaches the outside through what it is given.

## Impact

Code: `cmd/duq`, `internal/install`, `internal/install/screen`, the new `internal/pairing`, `.golangci.yaml`,
`AGENTS.md`, `docs/architecture.md`. Stored: nothing new. Dependencies: none. Absent on purpose: a test of
`duq deploy`; a package shared by `cmd/duq` and `cmd/duq-node` for the six lines that find a program's own directory
(a package, its import rule and its row would be more than the lines); a move of the name `channel/<adapter>`, which
is built once, by the composition root that reads and writes that secret; a change of a question, a text or an exit
status.
