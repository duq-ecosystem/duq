## 1. Tests

- [ ] 1.1 Telegram `command`: `/start`, `/start@<bot>`, `/start hello` with a `bot_command` entity at offset 0 carry
      `start`; `/help` carries `help`; a text beginning with `/` without the entity, and an entity not at offset 0,
      carry none; fails before the code
- [ ] 1.2 `accept`: the owner's bare `/start` goes into the journal with `command` `start` and its text as sent; fails
      before the code
- [ ] 1.3 The context of a model call shows an input with a command as `[command /<name>]`, a line break, and the text;
      an input without one as its text; fails before the code
- [ ] 1.4 The system text contains `[command /` (chosen-silence); fails before the code
- [ ] 1.5 `accept`: a stranger's `/start` sends the stranger's reply and keeps nothing (regression)
- [ ] 1.6 The pairing test passes unchanged (regression)

## 2. Code

- [ ] 2.1 `internal/channel`: `Inbound.Command` is the command's name (string, empty for none); `Command`,
      `NoCommand`, `Start` removed
- [ ] 2.2 `internal/channel/telegram`: `command` returns the name; `registry` removed
- [ ] 2.3 `internal/agent`: `accept` has no case for a command; `inputData.Command` (`command`, omitted when empty);
      the mark is added in the one place where an input's message enters the context; `system.md` names the mark
- [ ] 2.4 `internal/version/VERSION` `0.0.0.5`, `internal/version/notes/0.0.0.5.md`; `AGENTS.md` rows of the changed
      packages if they name the registry; `docs/capabilities.md`

## 3. Checks

- [ ] 3.1 Build, lint, all tests, `openspec validate --all --strict` green
- [ ] 3.2 Pull request, `ci` green on its head commit, merged by rebase

## 4. Production

- [ ] 4.1 After the deploy of `0.0.0.5`: the greeting of `0.0.0.5` arrives once
- [ ] 4.2 The owner's bare `/start`: `input.received` with `command` `start`, a turn follows
- [ ] 4.3 `/start hello` and `/help`: `command` in the journal, the turn's answer
