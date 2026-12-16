## Why

After the owner authorises the Claude CLI in the browser, `duq login` asked the owner to copy the token the CLI had
just printed and paste it back: the same work twice. And an installer waiting at a question ignored Ctrl-C.

## What Changes

- `duq login` with the engine `claude` takes the token from the screen `claude setup-token` leaves, checks it and
  keeps it. The question `Paste the token:` is gone.
- A token the CLI refuses ends the sign-in with an error instead of a second question.
- The Claude sign-in without a terminal fails at once instead of waiting for input that cannot come.
- An interrupt ends the installer while it waits for an answer.
- The owner step says `press Start, or send any message`: a chat that exists has no Start button.

## Capabilities

### Modified Capabilities
- `engine-claude`: the sign-in asks the owner nothing beyond what the Claude CLI asks.
- `install`: an interrupt ends the installer at a question.

## Impact

- `internal/engine/claude`: `Login`. `internal/install`: `ask`.
- New dependencies: `github.com/creack/pty`, the maintained pseudo-terminal library of Go, and
  `github.com/vito/midterm`, a maintained terminal emulator.
- Nothing new is stored.
