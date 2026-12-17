## 1. Tests

- [x] 1.1 `command`: `/start` and `/start@<bot>` with a `bot_command` entity spanning the text are `Start`; `/start hello`,
      `/help`, `/start` without an entity and a `bot_command` entity not at offset 0 are `NoCommand` (D-2); fails before
      the code
- [x] 1.2 `accept`: the owner's `Start` puts nothing into the inbox, appends nothing to the journal and sends nothing,
      on a channel whose sends fail and with no engine (D-3); fails before the code
- [x] 1.3 `accept`: a stranger's `Start` fails with the error of sending the stranger's reply and keeps nothing (D-3,
      regression)
- [x] 1.4 `accept`: the owner's `/help` with `NoCommand` goes into the inbox (regression)
- [x] 1.5 The pairing test `TestATelegramMessageCarriesTheCodeAsAStartCommandOrAsItself` passes unchanged (regression)

## 2. Code

- [x] 2.1 `internal/channel/channel.go`: `Command`, `NoCommand`, `Start`, `Inbound.Command` (D-1)
- [x] 2.2 `internal/channel/telegram/telegram.go`: `registry`, `command`, `take` sets the command (D-2)
- [x] 2.3 `internal/agent/agent.go`: `accept` returns for the owner's `Start` (D-3)
- [x] 2.4 `chosen-silence` spec delta and proposal name an undeclared command; `AGENTS.md` rows of `internal/channel`,
      `internal/channel/telegram` and `internal/agent`; `docs/capabilities.md` row of `start-signal`

## 3. Checks

- [ ] 3.1 Build, lint, image, all tests, govulncheck, gitleaks, `openspec validate --all --strict` green
- [ ] 3.2 Pull request, `ci` green on its head commit, merged by rebase

## 4. Production (by a person in the real Telegram)

- [ ] 4.1 `A bare start of the owner is not answered` (Start button and typed `/start`) and
      `A bare start with the bot's username is not answered`, with the journal read after each
- [ ] 4.2 `An undeclared command reaches the model`, `A start command with text reaches the model`
- [ ] 4.3 `A stranger's start gets the stranger's reply`
- [ ] 4.4 `The owner is still paired by the start link` at the next installation

## Workflow follow-up

- Archive after the production checks, after `formatted-answers`, `chosen-silence` and `live-answer`, which modify the
  same requirement of `telegram-text-turn` before it.
