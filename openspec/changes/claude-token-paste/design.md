## Context

`claude-token-question` asks the owner for the token `claude setup-token` printed in Duq's sign-in field and checks it
by one step of the CLI. The CLI breaks the token into rows of the terminal's width: the frame of a real sign-in on a
terminal of 40 columns, kept in the test that `claude-token-question` deleted, held the token as a row of 40
characters, `\r\n`, and the rest. What the field returns for a paste of two rows was measured with
`internal/install/screen/screentest` on a styled sign-in field of 80 columns:

- In bracketed paste (`ESC [200~ … ESC [201~`), a break `\r\n`, `\r` or `\n` inside the paste becomes a space in the
  field, which waits for Enter: `AAAA\r\nBBBB` is returned as `AAAA  BBBB`, `AAAA\rBBBB` as `AAAA BBBB`.
- Without bracketed paste, the break is Enter: the field returns the first row at once.

## Decisions

- **The normaliser and the rule are the Claude adapter's.** The sign-in field (`internal/install/screen`) stays
  general: it asks every engine's question and returns the answer without the spaces around it. What a subscription
  token looks like is known to the Claude adapter only, so `internal/engine/claude/signin.go` holds one function,
  `subscriptionToken`, which removes every white-space character of the answer (`strings.Fields`, then joined
  without a separator, as OpenClaw's `replaceAll(/\s+/g, "")`) and checks the result: the prefix
  `sk-ant-oat01-` and the length of at least 80 characters, the constants `tokenPrefix` and `tokenLength`, their one
  source.
- **A failed rule is a refusal.** `login` asks the question, passes the answer to `subscriptionToken`, and returns its
  error as `adapter.RefusalError` before `d.Check`: `provision.SignIn` shows its text and asks again, as it does for a
  token the CLI refuses. The texts are `the token does not start with sk-ant-oat01-` (checked first) and
  `the token is too short; paste the whole token`.
- **What the owner sees for a paste of two rows** (proved by unit tests on `screentest`, with the styled field, the
  attempts of `provision.SignIn` and a scripted CLI):
  - in bracketed paste: the rows come joined by a space, the normaliser joins them whole, and the CLI's check
    accepts the token;
  - without bracketed paste, on a terminal narrower than 80 columns: the first row is shorter than 80 characters and
    is refused by the rule before the CLI is asked; the second row, given as the next answer, does not start with
    `sk-ant-oat01-` and is refused the same way;
  - without bracketed paste, on a terminal of 80 columns: the first row has 80 characters and passes the rule, as it
    does in OpenClaw; the CLI's check refuses it with `the Claude CLI refused the token`, and it is asked again.
  In no case does the file `credential` hold a cut token.
- **No new mechanism.** No timer, limit or retry is added; the refusal path and its unlimited attempts are
  `signin-retry`'s.

## Structure

- `internal/engine/claude/signin.go`: `tokenPrefix`, `tokenLength`, `errTokenPrefix`, `errTokenLength`,
  `subscriptionToken`; `login` calls it between `d.Ask` and `d.Check`.
- `internal/engine/claude/signin_test.go`: the rule on its own through `login`, and the pastes on the styled field of
  `internal/install/screen` drawn on `screentest`, which the test imports (`$test` files are outside the import rules).
- Libraries: the standard library only (`strings`).

## Risks

- A row as wide as the terminal reaches the CLI once and costs one refused step; the owner sees the CLI's refusal and
  pastes again.
