## Context

`receive.go` holds two functions over `getUpdates`: `poll`, the long poll from an offset, and `updates`, the call
bounded by the long poll and its grace. `Receive` wraps `poll` in `backoff.Retry` with the exponential back-off, no
bound on the elapsed time, a warning logged per failed attempt, and `backoff.Permanent` for a token Telegram rejects
(`rejectsToken`: the statuses 401 and 404). `Paired` calls `poll` and, for the confirmation of the code's message,
`updates`, and returns the first error of either.

## Structure

No package, port, table, variable or library is added.

| Name | What changes | Decision |
|---|---|---|
| `telegram.updates` | Repeats a failed call by `backoff.Retry`, each attempt bounded as the one call was; a rejected token ends it with `refused` | D-1 |
| `telegram.poll` | Unchanged: asks through `updates` | D-1 |
| `telegram.Receive` | Its loop asks `poll` and returns its error; the `backoff.Retry` block is deleted from it | D-1 |
| `telegram.Paired` | Its code is unchanged; the sentence "A failed call ends it with the error" of its comment goes | D-2 |

`backoff.Retry` is documented at <https://pkg.go.dev/github.com/cenkalti/backoff/v5#Retry>: it returns the error a
`Permanent` wraps without another attempt, and the cause of its context when the context has ended.

## Decisions

- **D-1 The repetition lives where the call is made.** `updates` is the one caller of `bot.GetUpdates`. It runs the
  call under `backoff.Retry` with the options `Receive` had: `backoff.NewExponentialBackOff()`,
  `backoff.WithMaxElapsedTime(0)`, and a warning `telegram poll failed` with the error per failed attempt. Each
  attempt has its own bound of the long poll and its grace. An attempt whose error `rejectsToken` holds is
  `backoff.Permanent(refused(err))`. `Receive` and `Paired` are then two loops over one rule and neither states it.

  *Rejected:* the same `backoff.Retry` block written in `Paired`: two implementations of one rule, the defect itself.

- **D-2 The confirming call is repeated too.** `Paired` confirms the code's message by `updates` with a limit of one
  update and no timeout. It goes through the same function, so a confirmation that fails is asked again rather than
  ending a pairing whose code has already come.

## Risks

- A pairing against a Telegram that never answers waits until the owner interrupts the installer. It is what the core
  does with the same failure, and the warning of each failed attempt is logged.
