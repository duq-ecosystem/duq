## Why

The owner pairs by sending a code to the bot while `duq pair` waits by long polling. One `getUpdates` that fails
while it waits, a dropped connection or a server error of Telegram, ends the pairing with that error, and the owner
runs the install command again. The core does not behave so: `Receive` repeats a failed `getUpdates` after a growing
pause and ends only on a token Telegram rejects.

The rule "a failed `getUpdates` is asked again after a pause; a rejected token ends it" is written once, inside the
loop of `Receive` (`internal/channel/telegram/receive.go`), and is absent from the second loop over the same call,
`Paired` (`internal/channel/telegram/pairing.go`), whose comment and whose port's requirement say the opposite: "a
failed call ends it with the call's error". The project owner's decision of 22.12: the pairing goes on waiting, as
`Receive` does; a refused token still ends it.

## What Changes

- A `getUpdates` of the pairing that fails is asked again with the same parameters after a growing pause: the long
  poll, and the call that confirms the code's message. The pairing ends with an error only when Telegram rejects the
  token, or when its context ends.
- The rule is one function, `updates` of `receive.go`, the one place of the adapter that calls `getUpdates`. The
  repetition moves out of `Receive` into it; `Receive` and `Paired` both ask through it. No second implementation.
- An error of the pairing for a rejected token names the channel's credential, as the error of `Receive` and of the
  credential's check does.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `telegram-text-turn`: the repetition of a failed `getUpdates` holds for every `getUpdates` of the adapter, the
  pairing's included.
- `channel-choice`: `Paired` of the port `Pairing` no longer ends with the error of a failed call.

## Impact

Code: `internal/channel/telegram/receive.go` (`updates` repeats; the loop of `Receive` loses the repetition),
`pairing.go` (the comment of `Paired`).

Stored: nothing.

Dependencies: none added, none removed. The repetition is `backoff.Retry` of `github.com/cenkalti/backoff/v5`, the
library `Receive` already repeats with, with the same options.

Deliberately absent:

- No bound on how long or how many times the pairing repeats: it waits as `Receive` waits, until the code comes, the
  token is rejected or its context ends.
- No new variable: the pauses are the library's exponential back-off, as before.
- No change of the port `channel.Pairing` in `internal/channel/channel.go`: its comment promises no outcome of a
  failed call.
- No change of `Link` and of `Check`: `getMe` is asked once and its failure is the answer.
