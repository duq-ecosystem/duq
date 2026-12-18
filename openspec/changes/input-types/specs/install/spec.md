## MODIFIED Requirements

### Requirement: On a terminal the installer shows a styled dialogue
When its standard input and its standard output are both terminals, the installer SHALL show, top to bottom: the
wordmark `Duq` in the accent colour and the dim line `Personal AI assistant. Setting up this server.`; the menu
`Channel` (arrow keys and Enter); the chosen channel's credential field; the menu `Engine`; its steps; and
`✓ Duq is installed.` with the channel's dim closing line.

#### Scenario: Install on a terminal shows the styled dialogue
- **GIVEN** the production installation
- **WHEN** the install command of `README.md` is run as root on a terminal of the production server
- **THEN** the terminal shows the wordmark `Duq`, `✓ Database`, `✓ Starting Duq`, `✓ Node` and
  `✓ Duq is installed.`, and no line of Docker Compose or of `docker pull`

#### Scenario: Pipeline: Arrow-down and Enter choose the second engine
- **GIVEN** the styled engine menu on a terminal with the options `antigravity`, `claude` and `native`
- **WHEN** arrow-down and Enter are pressed
- **THEN** the answer is `claude`

#### Scenario: Pipeline: Ctrl-C at the token field ends the installer
- **GIVEN** `duq install` on a terminal, showing the wordmark and, after Enter on the channel menu, the credential field
  of the first channel
- **WHEN** Ctrl-C is pressed
- **THEN** it exits with 130, standard error ends with `duq: interrupted`, and the terminal is restored

### Requirement: A styled step shows a duck, then its outcome
On a terminal each step SHALL show an animated duck with the step's title while it runs, then `✓ <title>` when it
succeeds, or `✗ <title>` followed by the step's output when it fails; its output SHALL be shown only then. The steps
SHALL be `Engine runtime` (the runtime's installer, only when it runs), `Database`, `Starting Duq` and `Node`.

#### Scenario: Pipeline: A failing step shows its output
- **GIVEN** a step on a terminal whose command prints `boom` and fails
- **WHEN** the step runs
- **THEN** the screen shows `✗ <title>` followed by `boom`, and the step returns the command's error

#### Scenario: Pipeline: A step shows the duck while it runs and a check mark after
- **GIVEN** a step on a terminal whose command prints `noise` and succeeds
- **WHEN** the step runs
- **THEN** the screen shows the duck and the title while it runs, then `✓ <title>`, and never `noise`

### Requirement: The core does not start without an owner
Without an owner in the database the core SHALL NOT start, and its first start SHALL append no `owner.greeted`.

#### Scenario: Pipeline: Core without an owner does not start
- **GIVEN** a database without an owner
- **WHEN** the core starts
- **THEN** the start fails with `no owner is paired; run the install command on the server`, and the journal holds
  nothing

#### Scenario: Pipeline: The first start greets with the version
- **GIVEN** a database with an owner, an empty journal, and an engine signed in
- **WHEN** the core starts
- **THEN** the journal holds the input of its version, and the journal holds no `owner.greeted`
