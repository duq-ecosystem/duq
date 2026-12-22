## Context

`run` of `cmd/duq/main.go` printed `duq: ` and the error with its white space folded by `strings.Fields`; `run` of
`cmd/duq-node/main.go` printed `duq-node: ` and the error as it is. `internal/programs` holds what the two programs
and the installer agree on, and both programs import it.

## Structure

No package, port, table, variable or library is added.

| Name | What changes | Decision |
|---|---|---|
| `programs.ErrorLine` | New: the line a program named `program` ends with on an error | D-1 |
| `run` of `cmd/duq` | Prints `programs.ErrorLine("duq", err)`; returns 0 first | D-1, D-2 |
| `run` of `cmd/duq-node` | Prints `programs.ErrorLine("duq-node", err)` | D-1 |

`internal/programs` imports `strings` of the standard library, which its import rule allows.

## Decisions

- **D-1 One function gives the line.** `ErrorLine(program, err)` returns `<program>: `, the error with each run of
  its white space as one space, and a line break. Each `run` writes it to its standard error.

  *Rejected:* the same fold written a second time in `cmd/duq-node`: the rule would then have two writings that
  agree until one is changed. *Rejected:* one function that also returns the exit status: the statuses of `duq`
  come from `codedError`, which `duq-node` has not, and a silent error prints nothing.

- **D-2 `run` of `cmd/duq` returns 0 first.** With no error there is nothing to read of one, so the two checks of
  `err` around the print are one, before `codedError` is looked for.
