## Context

`claude setup-token` is a terminal program: it draws its dialogue by moving the cursor, redraws only the cells that
changed, and breaks a token wider than the terminal into rows. Its text cannot be read out of its output stream.

## Decisions

- `Login` refuses an input that is not a terminal before it starts the CLI.
- `Login` reads the size of the owner's terminal, puts it into raw mode for the time of the dialogue, and starts the
  CLI on a pseudo-terminal of that size (`github.com/creack/pty`). It copies the owner's typing to the pseudo-terminal
  and the CLI's output to the owner's terminal and to a terminal emulator of the same size (`github.com/vito/midterm`).
- When the CLI has exited, `Login` reads the rows of the emulator's screen: the token is the last text of the form
  `sk-ant-oat…` and the rows right below it that hold nothing but characters of a token. The CLI leaves an empty row
  under the token, and the line after it is a sentence, so no other row joins it.
- The token is checked by one step of the adapter, as before, and kept in `credentials`.
- A failure of writing to the owner's terminal kills the CLI before `Login` returns.
- `ask` of the installer waits for the answer and for the end of its context together; the read of the terminal that
  an interrupt leaves behind ends with the process.
- A process of the CLI holds a flag that the adapter sets before it closes the process's input or kills it; the
  goroutine that waits for the process writes `engine exited` only when the flag is not set. The check of `duq login`
  closes its engine, so its exit is not reported; an exit of the kept process that nobody asked for still is.
- `cmd/duq` runs `install` and `login` with one helper that owns their signal context: a command that fails after the
  context was cancelled by `SIGINT` or `SIGTERM` ends with the exit status 130 and `duq: interrupted`, whatever error
  the step it was at returned (a question's `context.Canceled`, a child process killed by the same Ctrl-C). The
  core's graceful stop, `healthcheck` and `login --status` keep their own signal handling and statuses.
