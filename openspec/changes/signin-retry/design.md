## Decisions

### D-1 The refusal is a value of the engine port

`engine.Refusal{Err}` implements `error` with the text of `Err` and unwraps to it, so that the adapters' own errors
(`errKeyRefused`, `errCodeRefused`) are still matched. An adapter returns it where it already named the refusal:
`native.Login` for `GET <URL>/models` answering that the key is not accepted, `claude`'s `token` for the refusal read
off the CLI's screen, `antigravity`'s `outcome` for a CLI that exited after the code (the new function `refused` builds
it from the CLI's output and exit, so that a test reads a recorded output). Each adapter's `Login` stops its CLI before
it returns, as before, so the next attempt starts the CLI anew.

### D-2 The loop is in `duq login`

`signInUntilAccepted(ctx, screen.SignIn, login)` calls `login` with the screen as the dialogue; an error that holds a
`Refusal` (`errors.As`, also through the `errors.Join` with the CLI's close) is shown with `Refused` and the loop goes
on; anything else, `nil` included, is returned. Ctrl-C cancels the context or returns `screen.ErrInterrupted` from the
field, neither a refusal. The time limits are those each attempt already has.

### D-3 The screen

`SignIn.Refused` of the styled screen prints `mark(false, text)` (the red cross of a failed step) through the screen's
line writer, above what follows; the plain one prints the text as a line.

## Testing

- `cmd/duq`: the loop with a login that is refused twice then succeeds, and one that fails otherwise.
- `internal/install/screen`: the styled refusal on its own row above the next question (pseudo-terminal and
  `github.com/vito/midterm`), the plain one as a line.
- The adapters: the recorded refusal of the Claude CLI and of the Antigravity CLI end the attempt with a `Refusal`.
- On production: a refused key and a refused Claude code are asked again.
