## ADDED Requirements

### Requirement: The default channel is configured
The core SHALL read the default channel from `DUQ_DEFAULT_CHANNEL`, which `deploy/.env.example` sets to `telegram` and
the installer writes. The core SHALL refuse to start, with the status 1 and one error line naming the variable, when
the variable is absent, names no channel the core runs, or names a channel that cannot lead the setup dialogue.

#### Scenario: Pipeline: The core refuses an unknown default channel
- **WHEN** the core starts with `DUQ_DEFAULT_CHANNEL=nothing`
- **THEN** it exits with the status 1 and `duq: DUQ_DEFAULT_CHANNEL: no channel named "nothing" is run by the core`

#### Scenario: The installer writes the default channel
- **WHEN** the install command has run on the production server
- **THEN** its `.env` holds `DUQ_DEFAULT_CHANNEL=telegram`

### Requirement: A channel that leads the setup deletes the owner's messages
A channel that can lead the setup dialogue SHALL hand over each message with the platform's identifier of the message
and the time it was sent, and SHALL delete a message it handed over when asked to.

#### Scenario: Telegram deletes a message of the owner
- **GIVEN** the owner's message in the private chat with the bot, handed over by the channel
- **WHEN** the channel is asked to delete it
- **THEN** the message is gone from the owner's chat

### Requirement: The core signs its engine in through the default channel
A core that starts with its engine signed out SHALL sign it in through a dialogue with the owner in the default
channel, for every engine. Each attempt SHALL show the owner the link of the engine's sign-in, if it has one, as
`<prompt>:` and the link on the next line, and SHALL ask for each value the sign-in needs; on success it SHALL send
`Signed in.`. The terminal of the installation SHALL ask nothing for it.

#### Scenario: Claude is signed in in the channel
- **GIVEN** a clean installation with the engine `claude`
- **WHEN** the owner, after the pairing, receives `Open this link to sign in to Claude:` with the link and
  `Paste the code from the page.`, opens the link, signs in and sends the code of the page
- **THEN** the code message disappears from the chat, the owner receives `Signed in.` and the greeting, and the
  owner's next message is answered

#### Scenario: Native is signed in in the channel
- **GIVEN** a clean installation with the engine `native`
- **WHEN** the owner receives `Send the API key of the model provider.` and sends a key the provider accepts
- **THEN** the key message disappears from the chat, the owner receives `Signed in.` and the greeting, and the
  owner's next message is answered

#### Scenario: Antigravity is signed in in the channel
- **GIVEN** a clean installation with the engine `antigravity`
- **WHEN** the owner receives `Open this link to sign in with Google:` with the link and
  `Paste the authorization code from the page.`, signs in and sends the code of the page
- **THEN** the code message disappears from the chat, the owner receives `Signed in.` and the greeting, and the
  owner's next message is answered

### Requirement: A failed attempt is reported and the owner starts the next one
An attempt that the runtime or the provider refused SHALL be reported to the owner as
`The sign-in failed: <error>. Send me any message to try again.`; the owner's next message SHALL start the next attempt
and SHALL be deleted. No attempt SHALL start without a message of the owner.

#### Scenario: A refused code is reported and the owner tries again
- **GIVEN** a sign-in of the engine `claude` waiting for the code
- **WHEN** the owner sends `nonsense`, then `again`, then the right code of the new link
- **THEN** the owner receives `The sign-in failed: the Claude CLI refused the code: …`, then a new link, then
  `Signed in.`, and none of the three messages is left in the chat

### Requirement: The owner's answers are not conversation
A message of the owner that answers a question of a sign-in SHALL be deleted at once and SHALL NOT enter the inbox or
the journal. A message that answers a question of a sign-in of a core that has since restarted SHALL be deleted, not
used, and answered with `That answer came to a sign-in that is no longer running; it was not used.` A message of
anybody else during a sign-in SHALL get the usual private reply.

#### Scenario: An answer leaves no trace in the journal
- **GIVEN** a completed sign-in in the channel
- **WHEN** the journal of the production database is read
- **THEN** it holds no event with the text of any answer of the sign-in

#### Scenario: An answer sent across a restart is not used
- **GIVEN** a sign-in waiting for its answer
- **WHEN** the core is stopped, the owner sends an answer, and the core is started again
- **THEN** the answer disappears from the chat, the owner receives
  `That answer came to a sign-in that is no longer running; it was not used.` and a new link

#### Scenario: Pipeline: A question covers the messages sent while it waits
- **GIVEN** the question store with a question answered and one waiting
- **WHEN** it is asked about a message sent before the first, during it, between the two, and after the second was
  asked
- **THEN** only the messages sent during a question are covered, and after the open questions are closed a message
  sent later is not

### Requirement: A signed-out engine signs in again in the channel
When a turn fails because the engine is signed out, the core SHALL start the sign-in dialogue in the default channel,
without any access to the server.

#### Scenario: An expired sign-in is renewed in the chat
- **GIVEN** a running core whose kept credential the runtime no longer accepts
- **WHEN** the owner sends `hello`
- **THEN** the owner receives `Turn failed: the engine is signed out.` and the link or the question of the sign-in, and
  after answering it, `Signed in.`, and the next message is answered

### Requirement: A failure of the dialogue stops the core
A send, a deletion or a record of the dialogue that fails SHALL stop the core with that error, after it is published
as the failed progress of the sign-in.

#### Scenario: Pipeline: The core stops when it cannot reach the owner
- **GIVEN** a core signing in whose default channel fails every send
- **WHEN** the dialogue sends the link
- **THEN** the agent's run ends with the error of the send, and a failed progress was published with it

### Requirement: The installer follows the sign-in
After the pairing the installer SHALL start Duq and its node and, when the engine is signed out, SHALL show
`Signing in the engine in <channel>` with each step the core reports, learnt from the core's events, and SHALL end when
the core reports `Signed in.`. The steps are `Sent you the sign-in link in <channel>.`,
`Waiting for your answer in <channel>.`, `Answer received.` and `The sign-in failed: <error>`.

#### Scenario: The terminal shows the progress and ends
- **GIVEN** a clean installation
- **WHEN** the owner completes the sign-in in the channel
- **THEN** the terminal has shown the steps above and ends with `Duq is installed.`, without a question after the
  engine's choice

#### Scenario: A second run with a signed-in engine follows nothing
- **GIVEN** the production installation with its engine signed in
- **WHEN** the install command runs again
- **THEN** it ends with `Duq is installed.` without showing `Signing in the engine in telegram`

### Requirement: Ctrl-C in the installer leaves the dialogue running
Ctrl-C while the installer follows the sign-in SHALL end the installer with `duq: interrupted` and the status 130 and
SHALL NOT end the dialogue in the channel.

#### Scenario: Ctrl-C leaves the dialogue running
- **GIVEN** the installer showing `Signing in the engine in telegram`
- **WHEN** the owner presses Ctrl-C and then completes the sign-in in the channel
- **THEN** the installer has ended with `duq: interrupted`, and the owner receives `Signed in.`

### Requirement: The installer shows the sign-in's steps
The installer's terminal SHALL show each step of the sign-in on a line of its own while it waits, and SHALL ask
nothing after the engine's choice.

#### Scenario: Pipeline: A styled follow shows each line and its end
- **GIVEN** the styled screen on a terminal
- **WHEN** it follows a title through two lines and the end
- **THEN** the terminal shows both lines and the title with the success mark

### Requirement: The Antigravity sign-in reads its CLI's screen inside its adapter
The Antigravity adapter SHALL run `agy login --no-browser` on a pseudo-terminal the owner does not see, SHALL take the
link it prints, SHALL type the code the owner sent, and SHALL take its exit as the outcome, within the two configured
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

### Requirement: The terminal sign-in is gone
`duq login` SHALL take only `--status`; without it it SHALL exit with the status 1 and
`duq: the engine is signed in through the default channel; duq login takes --status only`.

#### Scenario: Pipeline: duq login without --status refuses
- **WHEN** `duq login` runs
- **THEN** it exits with the status 1 and
  `duq: the engine is signed in through the default channel; duq login takes --status only`
