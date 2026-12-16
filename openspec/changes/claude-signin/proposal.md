## Why

After the owner authorises the Claude CLI in the browser, `duq login` asked the owner to copy the token the CLI had
just printed and paste it back. The owner did the same work twice.

## What Changes

- `duq login` with the engine `claude` takes the token from what `claude setup-token` prints, checks it and keeps
  it. The question `Paste the token:` is gone.
- A token the CLI refuses ends the sign-in with an error instead of a second question.

## Capabilities

### Modified Capabilities
- `engine-claude`: the sign-in asks the owner nothing beyond what the Claude CLI asks.

## Impact

- `internal/engine/claude`: `Login`.
- New dependency: `github.com/creack/pty`, the maintained pseudo-terminal library of Go.
- Nothing new is stored.
