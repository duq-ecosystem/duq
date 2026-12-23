## ADDED Requirements

### Requirement: Every question of a terminal is one drawing

On a terminal every question of the installer and of `duq login` SHALL be drawn one way: a menu or a field with
the help of its keys; while a submitted answer is checked, the field stays and the spinner turns under it
beside `Checking the answer`, and no key but Ctrl-C is taken; a refused answer stays in the field with the refusal
under it after ` *`; an accepted answer leaves the line `✓ <accepted>` in place of the field. Each answer SHALL be
checked once, without the spaces around it.

#### Scenario: Pipeline: The check of an answer is shown under the field while it runs
- **GIVEN** the styled token field on a terminal and a check that waits
- **WHEN** ` good ` and Enter are typed, keys are typed while the check waits, and the check then accepts
- **THEN** while the check waits the screen shows the duck beside `Checking the answer` under the field, which
  stays; the check was asked once, of `good`; the answer is `good`; and neither the field nor `Checking the answer`
  is left on the screen

#### Scenario: Pipeline: Ctrl-C while an answer is checked stops the check
- **GIVEN** the styled token field on a terminal and a check that waits for its context
- **WHEN** an answer and Enter are typed, and Ctrl-C is pressed under `Checking the answer`
- **THEN** the question ends with `ErrInterrupted` after the check has returned

#### Scenario: Pipeline: An answered menu leaves a check mark with the option
- **GIVEN** the styled engine menu on a terminal with the options `one`, `two` and `three`
- **WHEN** arrow-down and Enter are pressed
- **THEN** the screen shows `✓ Engine: two` and no option of the menu

#### Scenario: A refused token of the installer stays in its field
- **GIVEN** the install command of `README.md` on a terminal of a machine without an installation
- **WHEN** the owner types a token Telegram does not know into the field `Telegram bot token`, then the bot's token
- **THEN** the terminal shows `Telegram refused this token.` under the field, which stays with the first answer,
  then `✓ Telegram bot token`, and the installer goes on to the menu `Engine`

## MODIFIED Requirements

### Requirement: The styled token question is a field

On a terminal the question `Telegram bot token` SHALL be an input field with the description
`Create a bot with @BotFather and paste its token.`, whose input is visible; a token Telegram refuses SHALL show
`Telegram refused this token.` under the field, which stays for the next answer; an accepted token SHALL leave
`✓ Telegram bot token` in place of the field (`Every question of a terminal is one drawing`).

#### Scenario: Pipeline: A refused token is shown under the field
- **GIVEN** the styled token field on a terminal
- **WHEN** an answer whose check is refused is entered, and then one that is accepted
- **THEN** the screen shows `Telegram refused this token.` under the field, and the answer is the accepted one

### Requirement: Without a terminal the installer prints plain lines

Without a terminal on its input or its output the installer SHALL print each choice as the lines `<n>) <option>` and
`<question> [1-<n>]: `, the prompt of the channel's credential, the output of every command it runs and
`Duq is installed.`, and nothing else of its own. A refused answer SHALL print its refusal as a line and the prompt
again, and an accepted one nothing; an answer that names no option is refused with
`Answer with a number from 1 to <n>.`.

#### Scenario: Pipeline: Plain questions are lines
- **GIVEN** the installer without a terminal
- **WHEN** it asks for the token, which is refused once, and for the engine, answered with `7` and then `2`
- **THEN** it has printed `Telegram bot token (create a bot with @BotFather): `, `Telegram refused this token.`, the
  token question again, `1) antigravity`, `2) claude`, `3) native`, `Engine [1-3]: `,
  `Answer with a number from 1 to 3.` and `Engine [1-3]: ` again, and the answers are the accepted token and
  `claude`

#### Scenario: Pipeline: Plain steps print nothing of their own
- **GIVEN** the installer without a terminal
- **WHEN** a step whose command prints `noise` runs, and the installer closes
- **THEN** the output is `noise` followed by `Duq is installed.`

### Requirement: The port Screen of the installer asks and steps

`internal/install` SHALL declare `Screen`, one interface: `Header`, `Choose`, `Ask`, `Step` and `Done`. A question
interrupted by Ctrl-C SHALL return `ErrInterrupted`; one of a plain screen whose input ended, `ErrNoAnswer`. `Ask`
SHALL be the one mechanism that asks until an answer is accepted: a problem a check returns SHALL be shown under
the question, which stays for the next answer, and an error of a check ends the question with it. A `Question`
SHALL carry its title, its description, the prompt of a plain screen and the line a terminal shows once the answer
is accepted. `Step` SHALL return its work's error, and after a cancelled context the context's error once the work
has returned.

#### Scenario: Pipeline: A question whose check fails ends with its check's error
- **GIVEN** the plain screen and the styled screen
- **WHEN** a question is answered and its check returns an error
- **THEN** the question returns that error and is not asked again

#### Scenario: Pipeline: The installer writes nothing past its screen
- **WHEN** an installer on a screen in memory runs to its end
- **THEN** every line it showed went through the screen, and it wrote nothing to a stream of its own

### Requirement: The screens of the pairing and of a sign-in

`provision.Screen` (`Ask`, `Check`, `Steps`) and the method set of `screen.ForPairing` (`Pair`) SHALL be declared by
their callers. The screen of a sign-in SHALL be one type over the installer's screen: its `Ask` is that screen's
`Ask` with the accepted line `Signed in`, refusing an empty answer with `The answer is empty.` before the sign-in's
check. `Pair` SHALL show the link, then the line its work returned, and nothing of its own when the work failed on a
plain screen.

#### Scenario: Pipeline: A refused sign-in is shown and tried again
- **GIVEN** the styled sign-in screen and a check that refuses `sk-bad` with `the provider refused this key` and
  accepts `sk-good`
- **WHEN** `sk-bad` and Enter are typed, and then the answer is edited to `sk-good` and Enter is pressed
- **THEN** after the first answer the screen shows the one field with `sk-bad` and the refusal under it, no cross
  and no second field; the check was asked of each answer once; and after the second the screen shows `✓ Signed in`
  and neither the field nor the refusal

#### Scenario: Pipeline: The plain sign-in prints a refusal as a line and asks again
- **GIVEN** the plain sign-in screen whose input holds an empty line, a line of spaces, `bad` and ` key `, and a
  check that accepts `key` alone
- **WHEN** the question is asked
- **THEN** it has printed the prompt and `The answer is empty.` twice, the prompt and the check's refusal, and the
  prompt again; the check was asked of `bad` and of `key`

### Requirement: The package internal/provision

`internal/provision` SHALL hold the use cases of the commands the installer runs in a container: the status and the
keeping of a channel's credential, the keeping of a node's key, and the sign-in of the engine. It SHALL import the
standard library, `internal/secrets`, `internal/nodes` and `internal/engine/adapter`, and only `cmd/duq` SHALL
import it.

#### Scenario: Pipeline: The core imports nothing of the installer
- **WHEN** the linter runs over the repository
- **THEN** no file of `cmd/duq` that runs the core imports `internal/install`, and no package imports
  `internal/publicaddress`, which does not exist

### Requirement: The use cases of internal/provision

`provision.Credential` SHALL be the one read of a channel's kept credential, for the status of a credential,
`CredentialAccepted`, `KeepCredential` and the core. `CredentialAccepted` SHALL be the one question to the platform
about a kept credential, asked by `duq credential --accepted` alone. `NodeKey` SHALL keep `Key.Hash` of a `nodes.Key`
under `secrets.Node` of a `nodes.Name` and check nothing. `SignIn` SHALL show the steps an adapter declares of its
runtime's own sign-in, run that sign-in once on the owner's terminal, and then call the adapter's `Login` with the
screen once; it SHALL hold no loop: a refused answer is asked again by the screen's question.

#### Scenario: Pipeline: The core and the status read the channel's credential by one function
- **GIVEN** a store in memory without a credential of the default channel, and then with one
- **WHEN** `duq credential --status`, `duq credential --accepted` and the core are each called through the program's
  function
- **THEN** without a credential the status answers no and the core ends with
  `duq: the channel <name> has no credential; run the install command on the server`; with one the status answers
  yes and asks no platform, `--accepted` asks the platform about it, and the core builds its channel from it

#### Scenario: Pipeline: The steps are shown before the runtime's sign-in, and Duq's question follows it
- **GIVEN** an adapter that declares a step, a runtime's own sign-in and a question, and a screen in memory
- **WHEN** `provision.SignIn` runs it; again with a runtime's sign-in that fails; and again for an adapter without a
  runtime's sign-in
- **THEN** the first shows the step, runs the runtime's sign-in and asks the question on that screen, in this order;
  the second ends with the runtime's failure before the question; the third asks the question alone
