## ADDED Requirements

### Requirement: The Claude sign-in stops when the CLI's output is not what Duq expects
`duq login` with the engine `claude` SHALL wait for the CLI's link at most the link limit from the start of the CLI,
and for the CLI's token or refusal of the code at most the outcome limit from typing the owner's code. When a limit
passes, it SHALL stop the CLI, keep nothing, and exit with the status 1 and an error that names the CLI, its version
when its banner shows one, what was awaited and the limit, and says that the output of the installed Claude CLI is not
what Duq expects.

#### Scenario: Pipeline: The wait for the link stops at its limit
- **GIVEN** the output the Claude CLI 2.1.351 writes before its link, and a link limit of 30 seconds
- **WHEN** the limit passes before a link
- **THEN** the sign-in fails with `the Claude CLI 2.1.351 showed no sign-in link within 30 seconds: the output of the
  installed Claude CLI is not what Duq expects`

#### Scenario: Pipeline: A link within the limit is taken
- **GIVEN** the output the Claude CLI 2.1.351 writes up to its code field
- **WHEN** the sign-in waits for the link with a limit that has not passed
- **THEN** it takes the CLI's link

#### Scenario: Pipeline: The wait for the outcome of the code stops at its limit
- **GIVEN** the screen of the Claude CLI 2.1.351 with its link, and an outcome limit of 120 seconds
- **WHEN** the limit passes with neither a refusal nor the end of the CLI's output
- **THEN** the sign-in fails with `the Claude CLI 2.1.351 showed neither a token nor a refusal of the code within 120
  seconds: the output of the installed Claude CLI is not what Duq expects`

#### Scenario: Pipeline: A CLI without a version on its screen is named without one
- **GIVEN** output without the CLI's banner
- **WHEN** the link limit passes
- **THEN** the error starts with `the Claude CLI showed no sign-in link`

### Requirement: The Claude sign-in's time limits are configured
`duq login` SHALL read the link limit from `DUQ_ENGINE_SIGNIN_LINK_TIMEOUT` and the outcome limit from
`DUQ_ENGINE_SIGNIN_OUTCOME_TIMEOUT`, numbers of seconds above zero, and SHALL exit with the status 1 and an error naming
the variable when one is absent or not above zero. `deploy/.env.example` SHALL hold `30` and `120`.

#### Scenario: Pipeline: The sign-in refuses to start without its time limits
- **WHEN** `duq login` runs without `DUQ_ENGINE_SIGNIN_LINK_TIMEOUT`, or with `DUQ_ENGINE_SIGNIN_OUTCOME_TIMEOUT` set
  to `0`
- **THEN** it exits with the status 1 and one error line naming that variable

#### Scenario: The installer writes the sign-in's time limits
- **WHEN** the install command has run on the production server
- **THEN** its `.env` holds `DUQ_ENGINE_SIGNIN_LINK_TIMEOUT=30` and `DUQ_ENGINE_SIGNIN_OUTCOME_TIMEOUT=120`

### Requirement: The owner's code is awaited without a limit
The wait of the Claude sign-in for the owner to paste the code SHALL have no limit.

#### Scenario: The owner may take longer than the limits to paste the code
- **GIVEN** the install command on the owner's terminal with the engine `claude` signed out
- **WHEN** the owner waits at the field `Paste the code from the page` for more than three minutes, then pastes the
  code of the page
- **THEN** the install ends with `Duq is installed.`, and the owner's next message is answered

### Requirement: The pipeline checks the sign-in link of the Claude CLI an installation gets
The pipeline SHALL install the Claude CLI with the adapter's installer command at the time of its run, SHALL start the
adapter's sign-in on it up to the link, and SHALL fail when the adapter takes no link within the link limit, when the
link is not a claude.ai authorization address, or when the CLI's screen shows no version equal to the one the CLI
reports. It SHALL complete no sign-in.

#### Scenario: Pipeline: The installed Claude CLI shows its sign-in link
- **GIVEN** the Claude CLI installed by the adapter's installer command into a temporary home
- **WHEN** the adapter starts its sign-in and waits for the link with the link limit of `deploy/.env.example`
- **THEN** it takes a link `https://claude.ai/oauth/authorize?…`, the CLI's screen shows the version the CLI
  reports, and the CLI is stopped without a code
