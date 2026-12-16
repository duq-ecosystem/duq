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
