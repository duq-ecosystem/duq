## MODIFIED Requirements

### Requirement: A dialogue in the container has the installer's terminal
The pairing and the engine's sign-in SHALL pass through on the terminal without progress lines of Docker Compose, in
a terminal of the kind of the installer's (`TERM`). A pairing or a sign-in that ends with the exit status 130 SHALL
end the installer as an interruption: with the exit status 130 and no line of the installer's own, so that the line
`duq: interrupted` the command in the container printed is the only one, on a line of its own.

#### Scenario: Ctrl-C in the pairing ends the installer
- **GIVEN** the install command on a terminal, waiting with `Waiting for you in Telegram`
- **WHEN** the owner presses Ctrl-C
- **THEN** the terminal shows `duq: interrupted` once, on a line of its own, the command ends with the status 130,
  and no owner is stored

#### Scenario: Pipeline: Ctrl-C at the key question of the installer shows one line
- **GIVEN** `duq install` on a terminal with the engine `native` without a key, at `API key of the model provider:`
- **WHEN** Ctrl-C is pressed
- **THEN** it exits with 130, and the terminal shows `duq: interrupted` once, on a line of its own
