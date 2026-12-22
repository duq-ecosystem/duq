## Why

On the production installation the owner copied the token `claude setup-token` printed and pasted it into Duq's
field `Token the Claude CLI printed above`, and the CLI refused it. The CLI breaks the token, about 108 characters
long, into rows of the terminal's width with a line break after each full row, so a copy of it with the mouse holds
that break. The field, in bracketed paste, turned the break into a space; Duq passed the token with the space to the
CLI, which refused it. A terminal without bracketed paste sends the break as Enter, so the field takes the first row
as the whole answer.

The owner ordered the Claude sign-in done as OpenClaw does it. OpenClaw's setup-token path
(`extensions/anthropic/auth.runtime.ts`, `src/plugins/provider-auth-token.ts`) removes every white-space character
from the pasted answer and checks the result's prefix `sk-ant-oat01-` and its length of at least 80 characters before
it keeps the token.

## What Changes

- The Claude adapter's attempt removes every white-space character from the answer to its token question, inner line
  breaks and spaces included, before anything else is done with it.
- The Claude adapter checks the result against one named rule before the CLI is asked: it starts with
  `sk-ant-oat01-` and is at least 80 characters long. An answer that fails it ends the attempt with a refusal of its
  own, `the token does not start with sk-ant-oat01-` or `the token is too short; paste the whole token`, which is
  shown and asked again as a token the CLI refuses is (`adapter.RefusalError`), without a step of the CLI.
- Everything else of `claude-token-question` stays: the CLI's own `setup-token` on the owner's terminal, Duq's
  question, the check by one step of the CLI, the file `credential`, `CLAUDE_CODE_OAUTH_TOKEN`.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `engine-claude`: the answer to the token question is normalised and checked for the form of a subscription token
  before the CLI is asked.

## Impact

Code: `internal/engine/claude/signin.go` and its test.

Stored: nothing new; the token stays in the file `credential` of the engine's directory, its one place.

Deliberately absent: any change of Duq's sign-in field, which stays general for every engine and returns the answer
without the spaces around it; a hidden field; reading the CLI's screen; a check of the token's characters beyond its
prefix and its length; a limit on attempts. A row of the token as wide as the terminal, 80 characters on a terminal
of 80 columns, passes the rule, as it does in OpenClaw, and is refused by the CLI's check and asked again.

Dependencies: none added, none removed.

This change builds on `claude-token-question`, which is not archived yet; it is archived after it.
