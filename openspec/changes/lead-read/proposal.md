## Why

The lead's reading of `master` found five places that say more than one thing under one name: the reader of a
configuration struct skips, without a word, a field tagged `env` that it cannot reach; `Manager.connector` returns
four values; `manager.New` takes nine positional parameters; the sign-in of a connector bounds itself and tells its
end in one function; and the installer's `configure` returns four values while `credentialAndOwner` both reads what
the stack holds and acts on it.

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
- Nothing else changes: no text, no timing, no question, no exit status.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `architecture`: no variable of a configuration struct is skipped; a function returns one value of its duty.

## Impact

Code: `internal/environment`, `internal/connectors/manager`, `cmd/duq/core.go`, `internal/install/install.go`, the
tests that build a manager, `AGENTS.md`. Stored: nothing. Configuration: nothing added. Dependencies: none. Absent on
purpose: any change under `internal/engine`, `internal/agent` and `internal/channel`; a check of a nil pointer to a
struct of variables, which the reader also leaves unread; it is not named by the reading, and is left for the owner
to decide.
