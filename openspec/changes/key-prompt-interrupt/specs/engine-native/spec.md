## ADDED Requirements

### Requirement: Ctrl-C at the key question interrupts the sign-in
On a terminal, Ctrl-C at the question `API key of the model provider:` SHALL end `duq login` with the single line
`duq: interrupted` on standard error and the exit status 130, with the terminal restored and no key kept. The install
command SHALL then end as an interruption.

#### Scenario: Ctrl-C at the key question ends the sign-in
- **GIVEN** `duq login` with the engine `native` without a key, at `API key of the model provider:` on a terminal
- **WHEN** the owner presses Ctrl-C
- **THEN** it exits with 130, standard error is `duq: interrupted`, the terminal echoes and edits lines again, and
  `duq login --status` exits with 1

#### Scenario: Ctrl-C at the key question ends the installer
- **GIVEN** the install command with the engine `native` at `API key of the model provider:` on a terminal
- **WHEN** the owner presses Ctrl-C
- **THEN** the command prints `duq: interrupted`, ends with the status 130, and the shell prompt returns
