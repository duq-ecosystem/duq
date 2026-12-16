## MODIFIED Requirements

### Requirement: Ctrl-C at the key question interrupts the sign-in
On a terminal, Ctrl-C at the question `API key of the model provider:` SHALL end the question's line and end
`duq login` with the single line `duq: interrupted` on standard error, on a line of its own, and the exit status 130,
with the terminal restored and no key kept. The install command SHALL then end as an interruption.

#### Scenario: Ctrl-C at the key question ends the sign-in
- **GIVEN** `duq login` with the engine `native` without a key, at `API key of the model provider:` on a terminal
- **WHEN** the owner presses Ctrl-C
- **THEN** it exits with 130, standard error is `duq: interrupted`, shown on a line of its own, the terminal echoes and
  edits lines again, and `duq login --status` exits with 1

#### Scenario: Ctrl-C at the key question ends the installer
- **GIVEN** the install command with the engine `native` at `API key of the model provider:` on a terminal
- **WHEN** the owner presses Ctrl-C
- **THEN** the command prints `duq: interrupted` once, on a line of its own, ends with the status 130, and the shell
  prompt returns

#### Scenario: Pipeline: Ctrl-C at the key question ends its line
- **GIVEN** the key question on a terminal, with `sk-` typed
- **WHEN** Ctrl-C is pressed
- **THEN** the sign-in returns the interruption, and what is written next starts on a new line after `sk-`
