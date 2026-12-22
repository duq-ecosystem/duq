## Why

The rule "a command that fails after `SIGINT` or `SIGTERM` arrived was interrupted" is written in `cmd/duq` twelve
times: every command that waits for the owner wraps each of its own returns in `interrupted(ctx, …)`. A return that
is not wrapped is a hole: `duq deploy` and `duq switch` given wrong arguments, and `duq install` whose directory
cannot be read, end with their own error after a signal. Each new command, and each new return of an old one, has to
remember the wrap.

`duq deploy` builds the host of its commands with the standard input of the process and then removes it
(`machine.In = nil`): a value built wrong and then corrected.

## What Changes

- The table of commands marks the commands that wait for the owner (`login`, `install`, `pair`, `credential`,
  `node`, `deploy`, `switch`) and ends them as an interrupt in one place. `healthcheck` and `engine`, a server whose
  failed stop after `SIGTERM` is its own error, stay outside, as the core does.
- `program.host` is given the standard input its commands read; `duq deploy` gives none.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `foundation`: a new requirement, the table of commands is the one place of an interrupt.

## Impact

Code: `cmd/duq/main.go` (`forOwner` in place of `interrupted`; the table), `cmd/duq/{login,pair,credential,node,
install,switch,deploy}.go` (the twelve wraps go), `cmd/duq/install.go` (`host` takes the input).

Stored: nothing. Dependencies: none.

Deliberately absent: no change of what an interrupt prints or of its exit status; no change of the core or of
`duq engine`.
