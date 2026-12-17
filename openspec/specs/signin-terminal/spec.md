# signin-terminal Specification

## Purpose

TBD - created by archiving change signin-terminal. Update Purpose after archive.

## Requirements

### Requirement: The engine is signed in on the installer's terminal
`duq login` SHALL run the sign-in of the configured engine on its terminal, through Duq's screen of a sign-in, for
every engine: the engine's link, if it has one, and each value the sign-in asks for. A refused attempt SHALL be followed
by a new one, as `A refused attempt is shown and a new one starts` of `signin-retry` says; any other failure SHALL end
it with the status 1 and `duq: <error>`; Ctrl-C SHALL end it with the status 130 and `duq: interrupted`. The core SHALL
NOT sign its engine in.

#### Scenario: The owner signs the Claude engine in on the terminal
- **GIVEN** the install command run over SSH on a terminal, with the engine `claude` signed out
- **WHEN** the sign-in step comes, the owner opens the link Duq shows and pastes the code of the page into the field
- **THEN** the command ends with `Duq is installed.`, and the owner receives the greeting of the version in Telegram

#### Scenario: The owner signs the Antigravity engine in on the terminal
- **GIVEN** the install command run over SSH on a terminal, with the engine `antigravity` signed out
- **WHEN** the sign-in step comes, the owner opens the link Duq shows and pastes the authorization code into the field
- **THEN** the command ends with `Duq is installed.`, and the owner's next message in Telegram is answered

#### Scenario: A refused key ends the install command
- **GIVEN** the install command on a terminal with the engine `native` signed out
- **WHEN** the owner types a key the provider refuses into the field `API key of the model provider`
- **THEN** the terminal shows `✗ the provider refused this key` and the field again, and the install command goes on
  once a key the provider accepts is typed

### Requirement: Every link is drawn by one function of the screen
The sign-in of every engine and the pairing SHALL show a link through the one `Link` of the screen: `<prompt>:`, the
row of buttons of `link-buttons`, the whole link on the next row as one run of characters that the terminal wraps
itself, the hint line of `link-buttons`, and the QR code by the pairing's rule. The link's rows SHALL NOT be written
again while the owner uses it, and no mouse tracking mode or alternate screen SHALL be turned on.

#### Scenario: Pipeline: The link is one line the terminal wraps at 40, 80 and 120 columns
- **GIVEN** the pairing's link, the Claude CLI's link and a Google authorization link, on terminals of 40, 80 and 120
  columns
- **WHEN** each is shown by the sign-in, then its field, and by the pairing, then its wait, while focus leaves and
  returns
- **THEN** the output without its hyperlink sequences holds the link once as one run of characters, every hyperlink
  sequence carries the exact link, the rows under the buttons joined are the link and are the same after the wait, and
  no sequence turns on a mouse tracking mode or the alternate screen

#### Scenario: The owner copies the link from the terminal panel of the desktop application
- **GIVEN** the install command run over SSH in the terminal panel of the Claude desktop application, with the engine
  `claude` signed out
- **WHEN** the owner triple-clicks the link, presses Ctrl+Shift+C and pastes into the browser
- **THEN** the pasted text is the whole link and the installer still waits in the code field

### Requirement: The sign-in asks in Duq's field
Each value a sign-in asks for SHALL be asked in a field titled with the question that stays, with `The answer is
empty.` under it, while the answer is empty, and SHALL be returned without the spaces around it. Without a terminal
the question SHALL be asked as the line `<question>: ` until a line is not empty.

#### Scenario: Pipeline: An empty answer is asked again
- **GIVEN** the styled sign-in screen and the plain one
- **WHEN** each is answered with an empty line, then with a code
- **THEN** the styled screen shows `The answer is empty.` under the field and each returns the code

### Requirement: The Antigravity sign-in reads its CLI's screen inside its adapter
The Antigravity adapter SHALL run `agy login --no-browser` on a pseudo-terminal the owner does not see, SHALL take the
link it prints, SHALL type the code the owner typed, and SHALL take its exit as the outcome, within the two configured
limits of a sign-in that reads its runtime's screen. A refused code SHALL end the attempt with
`the Antigravity CLI refused the code: <text>`. The pipeline SHALL check the link of the CLI an installation gets.

#### Scenario: Pipeline: The installed Antigravity CLI shows its sign-in link
- **GIVEN** the Antigravity CLI installed by the adapter's installer command into a temporary home
- **WHEN** the adapter starts its sign-in and waits for the link with the link limit of `deploy/.env.example`
- **THEN** it takes a link `https://accounts.google.com/o/oauth2/auth?…` whose `redirect_uri` is on
  `antigravity.google`, and the CLI is stopped without a code

#### Scenario: Pipeline: A refused Antigravity code is named with the CLI's text
- **GIVEN** the output the Antigravity CLI 1.5.32 writes for a made-up code
- **WHEN** the adapter reads its outcome
- **THEN** the attempt fails with `the Antigravity CLI refused the code: token exchange failed: oauth2:
  "invalid_grant" "Malformed auth code."`

#### Scenario: Pipeline: The wait for the Antigravity link stops at its limit
- **GIVEN** output without the prompt for the code, and a link limit of 30 seconds
- **WHEN** the limit passes
- **THEN** the attempt fails with `the Antigravity CLI showed no sign-in link within 30 seconds: the output of the
  installed Antigravity CLI is not what Duq expects`

### Requirement: The core greets in the configured default channel
The core SHALL read `DUQ_DEFAULT_CHANNEL`, which `deploy/.env.example` sets to `telegram`, and SHALL refuse to
start, with the status 1 and one error line naming the variable, when it is absent or names no channel the core runs.

#### Scenario: Pipeline: The core refuses an unknown default channel
- **WHEN** the core starts with `DUQ_DEFAULT_CHANNEL=nothing`
- **THEN** it exits with the status 1 and `duq: DUQ_DEFAULT_CHANNEL: no channel named "nothing" is run by the core`

### Requirement: The setup dialogue in the channel is gone
The database SHALL hold no table `sign_in_questions`, and `duq.signin.v1.Progress` SHALL be retired.

#### Scenario: Pipeline: The migrations drop the questions table
- **WHEN** the migrations are applied to an empty database
- **THEN** the database holds no table `sign_in_questions`

#### Scenario: Pipeline: The retired message passes the breaking check
- **WHEN** the pipeline runs the Buf breaking check against a base commit that holds `duq/signin/v1/progress.proto`
- **THEN** it exits with code 0, the file being named under `FILE_NO_DELETE` in `proto/buf.yaml`
