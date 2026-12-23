## Structure

No package, port, table, variable or library is added.

| Name | What changes | Decision |
|---|---|---|
| `forOwner` (`cmd/duq/main.go`) | Also ends as `errInterrupted` a command whose error holds the end of a program that the owner's Ctrl-C ended | D-1 |
| `programInterrupted` (`cmd/duq/main.go`) | New, not exported: whether an error holds such an end | D-1 |

## Decisions

- **D-1 The table reads how the owner's program ended.** A command of the table that waits for the owner ends as
  an interrupt on one of three signs, all read in `forOwner`: a signal arrived at `duq`; a question of Duq's screen
  returned `install.ErrInterrupted`; the command's error holds, by `errors.As`, a value with `Sys() any` (as
  `*exec.ExitError` of `os/exec` is) whose `syscall.WaitStatus` tells that `SIGINT` ended the program or that it
  exited with `programs.StatusInterrupted`. The two forms are the two ways a terminal's Ctrl-C ends a program: in
  the line discipline the terminal sends `SIGINT` to every program in its foreground, and a program in raw mode
  reads the byte and exits with 130 by convention. `process.SignIn` wraps the runtime's `*exec.ExitError` with
  `%w`, so the status reaches the table as it is.

  The form of `SIGINT` also closes a race the pipeline met in `test/compose`
  (`TestCtrlCAtTheDatabaseStepOfTheInstallerEndsIt`): at a step of the installer the terminal's `SIGINT` reaches
  `docker compose` and `duq` at once, and the step could return the error of the ended program before the signal
  was known to the context of `duq`, so the installer ended with 1 and `signal: interrupt`. The end of the program
  is the same fact as the signal, and the table now reads it as such.

  A dialogue in the container that ended with 130 is not such an error: `compose.ended` returns
  `install.ErrDialogueInterrupted` in its place, and `duq install` ends on it silently, as before, because the
  command in the container printed the line.

  *Rejected:* an error of an interruption returned by `process.SignIn`. `internal/engine/process` may import neither
  `internal/install` nor `internal/programs` (`A-3`), so it would be a second name of one thing that the table
  would have to read beside `install.ErrInterrupted`.

  *Rejected:* the reading in `duq login` alone. The table is the one place of an interrupt (`foundation`).
