## ADDED Requirements

### Requirement: An interrupt ends the installer at a question
`duq install` and `duq login` SHALL end with the exit status 130 and the single line `duq: interrupted` on standard
error when they fail after `SIGINT` or `SIGTERM` arrived, whatever the step they were at returned; the installer SHALL
end so while it waits for an answer.

#### Scenario: Ctrl-C at a question ends the installer
- **GIVEN** the install command waiting at `Is this you? [y/n]:`
- **WHEN** the owner presses Ctrl-C
- **THEN** the command prints `duq: interrupted`, ends with the exit status 130, and the shell prompt returns

#### Scenario: Pipeline: SIGINT at the first question ends the installer
- **GIVEN** `duq install` waiting at `Telegram bot token (create a bot with @BotFather):` for an input nobody writes to
- **WHEN** it receives `SIGINT`
- **THEN** it exits with 130 and standard error is `duq: interrupted`
