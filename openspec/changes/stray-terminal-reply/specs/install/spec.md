## ADDED Requirements

### Requirement: A line with the duck sends the terminal no query
A step of the installer, the wait of the pairing and the check of a sign-in's answer on a terminal (the lines with the
duck, which have no input field) SHALL send the terminal no query, at their start or at their end, and SHALL NOT read
it, so that no reply of the terminal is left for its next reader, however long the round trip of the link.

#### Scenario: A second install shows the sign-in screen without a stray reply
- **GIVEN** the production installation with the engine `claude` signed out, and a terminal over `ssh -t` whose round
  trip exceeds 500 ms
- **WHEN** the install command of `README.md` runs again over the existing configuration
- **THEN** the Claude CLI's sign-in screen shows no terminal reply such as `^[[?61;1;21;22c`, neither before it nor in
  its input line

#### Scenario: Pipeline: A line with the duck sends the terminal no query
- **GIVEN** a step, the wait of the pairing and the check of a sign-in's answer, each on a terminal
- **WHEN** each runs and ends
- **THEN** nothing it drew holds `ESC [ ? 2026 $ p`, `ESC [ ? 2027 $ p`, `ESC [ ? u` or `ESC [ c`

### Requirement: Ctrl-C at a line with the duck is the terminal's SIGINT
Ctrl-C at a line with the duck SHALL be the SIGINT of the terminal, which stops the line's command and ends the
command that shows the line as an interrupt does: `duq install` with the exit status 130 and `duq: interrupted` once,
on a line of its own.

#### Scenario: Ctrl-C at a step ends the installer
- **GIVEN** the install command on a terminal, at `Database and bus`
- **WHEN** the owner presses Ctrl-C
- **THEN** the terminal shows `duq: interrupted` once, on a line of its own, and the command ends with the status 130

#### Scenario: Pipeline: An interrupted step stops its command first
- **GIVEN** a step on a terminal whose command runs until it is stopped
- **WHEN** the installer's context is cancelled, as the SIGINT of Ctrl-C does
- **THEN** the step returns the cancellation, and only after its command stopped

#### Scenario: Pipeline: Ctrl-C at the database step ends the installer
- **GIVEN** `duq install` on its controlling terminal, over an installation whose owner is known, at `Database and bus`
- **WHEN** Ctrl-C is pressed
- **THEN** it exits with 130, and the terminal shows `duq: interrupted` once, on a line of its own
