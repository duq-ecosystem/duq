## MODIFIED Requirements

### Requirement: An interrupt ends the pairing
`duq pair` SHALL end with the exit status 130 and the single line `duq: interrupted` on standard error, on a line of
its own, when it fails after `SIGINT` or `SIGTERM` arrived or when Ctrl-C is pressed in its styled wait.

#### Scenario: Ctrl-C ends the pairing
- **GIVEN** the install command waiting after `Open this link in Telegram: <link>`
- **WHEN** the owner presses Ctrl-C
- **THEN** the command prints `duq: interrupted` and ends with a non-zero status, and no owner is stored

#### Scenario: Pipeline: The line after Ctrl-C in the styled wait is a line of its own
- **GIVEN** the styled pairing on a terminal, waiting with `Waiting for you in Telegram`
- **WHEN** Ctrl-C is pressed and a line is written after the wait ended
- **THEN** the wait returns the interruption, and that line is a row of its own on the screen
