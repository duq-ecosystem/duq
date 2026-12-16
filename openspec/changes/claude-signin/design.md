## Context

`claude setup-token` draws its dialogue on a terminal and prints the token there. It prints nothing without one.

## Decisions

- `Login` starts the CLI on a pseudo-terminal (`github.com/creack/pty`) of the size of the owner's terminal, puts the
  owner's terminal into raw mode for the time of the dialogue, copies the owner's typing to the pseudo-terminal and
  its output to the owner's terminal and to a buffer.
- When the CLI has exited, `Login` removes the control sequences from the buffer and takes the last text of the form
  of a subscription token, joining the lines a narrow terminal breaks it into.
- The token is checked by one step of the adapter, as before, and kept in `credentials`.
- No token in the output, a refused token, or a failed step ends `duq login` with a non-zero status and the error.
