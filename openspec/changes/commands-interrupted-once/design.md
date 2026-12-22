## Context

`run` in `cmd/duq/main.go` gives every command a context that `SIGINT` and `SIGTERM` cancel. `interrupted(ctx, err)`
turned an error returned in an ended context, or `install.ErrInterrupted`, into `errInterrupted` (exit status 130,
`duq: interrupted`), and each command called it on its returns.

## Decisions

- **D-1 One wrapper in the table.** `forOwner(command)` returns the command whose error is so turned;
  `program.commands` wraps the seven rows of the commands that wait for the owner. It is not applied in
  `program.run` to every row: `duq engine` serves until a signal, and an error of its stop after `SIGTERM` would be
  told as `interrupted` and lost; the core, which is no row, is in the same position.

  `duq install` keeps its own turn of `install.ErrDialogueInterrupted` into the silent `errInterruptedShown`; the
  wrapper, outside it, still makes a signal's interrupt the printed one, as before.

- **D-2 `host` takes the input.** `program.host(dir, in)` builds `compose.Host` once; `install` and `switch` give the
  standard input of the process, `deploy` gives none. The parameter is an `io.Reader`, the type of `Host.In`, so that
  no input is the nil interface.

## Risks

A wrong argument of `deploy` or `switch` given after a signal arrived now ends with 130 and not 2.
