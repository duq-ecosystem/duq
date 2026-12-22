## Why

The lead's reading of `master` found five places that say more than one thing under one name: the reader of a
configuration struct skips, without a word, a field tagged `env` that it cannot reach; `Manager.connector` returns
four values; `manager.New` takes nine positional parameters; the sign-in of a connector bounds itself and tells its
end in one function; and the installer's `configure` returns four values while `credentialAndOwner` both reads what
the stack holds and acts on it.

A fresh reading of `master` found six more: the port of the nodes holds the metadata of the tunnel a node opens,
which only the tunnel's two sides use; the port of the secrets holds the size of the key of its Postgres adapter's
cipher; the agent's table of the kinds of an input is split in two, so a kind missing from the second panics at its
first turn; `duq-node` writes the names of its variables by hand beside their tags; the directory of the programs in
the image is written in two packages; and `.golangci.yaml` holds one depguard rule and one exclusion twice.

## What Changes

- `environment.Parse` refuses, with an error that names the field, a configuration struct that holds an unexported
  field tagged `env`, or an unexported struct field that holds one at any depth. Today such a field is skipped and
  the program runs with its zero value. A person can observe it: a program built with such a struct ends at its start
  instead of running without the variable.
- `environment.Parse` names the variable of a value that does not parse in an exported, named (not embedded) struct
  field. Today its error starts with an empty name. A person can observe it in the line a program ends with.
- `Manager.connector` returns one value, the resolution of a server (the connector, whether it is kept, the text told
  when Duq does not connect it), and an error.
- `manager.New` takes one struct of its dependencies and the manager's `Config`.
- The sign-in of a connector is two functions: one bounds it (the start and the whole time), one tells its end.
- `install.configure` returns one value (the variables of `.env`, the engine adapter, the installation of the default
  channel); `credentialAndOwner` becomes the reading of the three statuses and the acts that follow them, each a
  function of one duty.
- The metadata a node opens its tunnel with (the name's key, the key's key and its scheme) moves from the port
  `nodes` to the new package `internal/tunnel`, imported only by `internal/nodes/link` and `internal/node`.
- The size of the store's key moves from the port `secrets` to its adapter `internal/secrets/postgres`, which takes it
  from its cipher; the installer is given it in its options by `cmd/duq`.
- The table of the kinds of an input holds what precedes the step of a turn of each kind; the second table of
  `turns` is gone, and an entry without one of its parts does not build.
- `duq-node` names its variables in its errors by `environment.Name`.
- The directory of the programs in the image is one constant of `internal/install`.
- `.golangci.yaml` holds each rule once.
- The production installation found that the Antigravity runtime's `inputTokens` leaves out what it read from its
  cache: the adapter's input tokens become the runtime's input with its cache reads and writes, so the cache count of
  a call is never above its input and the compaction reads the whole context.
- Nothing else changes: no text, no timing, no question, no exit status.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `architecture`: no variable of a configuration struct is skipped; a function returns one value of its duty.
  A port holds none of its adapter's protocol; every kind of an input has every part in one entry.
- `prompt-cache`: the input tokens of an Antigravity call hold its cache reads and writes.

## Impact

Code: `internal/environment`, `internal/connectors/manager`, `cmd/duq/core.go`, `internal/install/install.go`, the
tests that build a manager, `AGENTS.md`. Stored: nothing. Configuration: nothing added. Dependencies: none. Absent on
purpose in the lead's reading: any change under `internal/engine`, `internal/agent` and `internal/channel`; a check of a nil pointer to a
struct of variables, which the reader also leaves unread; it is not named by the reading, and is left for the owner
to decide.

The fresh reading: `internal/nodes`, `internal/tunnel` (new), `internal/nodes/link`, `internal/node`,
`internal/secrets`, `internal/secrets/postgres`, `internal/install`, `internal/install/compose`, `cmd/duq`,
`cmd/duq-node`, `internal/agent`, `.golangci.yaml`, `docs/architecture.md` (`A-2`), `AGENTS.md`. Stored: nothing.
Configuration: nothing added. Dependencies: none. Absent on purpose: the paths of the core's routes the installer
writes (`/health`, `/nodes/`, `/oauth/`) stay where they are: their sources are `internal/api` and the port
`connectors`, which the installer may not import, and no package both may import holds them; the address of the model
provider in `deploy/.env.example`, a placeholder of the example configuration; `mcpbridge.ToolPrefix`, accepted.

The production finding: `internal/engine/antigravity`, `internal/dialog` (its doc). Stored: nothing new; the
`input_tokens` of an Antigravity `model.replied` holds the whole input. Absent on purpose: any change to `native`,
whose `prompt_tokens` already holds its cached tokens.
