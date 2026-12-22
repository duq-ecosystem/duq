## ADDED Requirements

### Requirement: A draft of the port Drafts has no outcome
`internal/channel` SHALL declare the port `Drafts`, whose `Draft` shows a draft, its text and its thinking, in place
of the last draft of the same identifier at an address, and returns nothing. A draft is a convenience and has no
outcome: one the platform does not show, for its limits or for any failure, is the adapter's to log, and the answer
is sent all the same. The port declares no error of a draft.

#### Scenario: Pipeline: A draft the platform does not show leaves the turn its answer
- **GIVEN** an agent whose channel with drafts fails every call with an error
- **WHEN** the engine reports the text `Hi`, the channel stops failing, and the engine returns the answer `Hi`
- **THEN** the channel was asked for the first draft and for the draft of `Hi`, the turn does not fail, and the
  owner is sent `Hi`

## MODIFIED Requirements

### Requirement: The port Channel
`internal/channel` SHALL declare the port `Channel`: its name; `Receive`, which hands every arrival to the
application's callback, confirms a message to the platform only after `accept` returned nil, ends with `accept`'s
error, and returns the error of `ctx` when `ctx` ends; and `Send`, which posts one message of a text to an address.
An error of `Send` that is `channel.ErrRefused` SHALL be a message refused for good; any other error of it, a
message that did not arrive.

#### Scenario: Pipeline: A press the application did not accept is not confirmed to the platform
- **GIVEN** a channel whose `accept` returns an error for a press
- **WHEN** `Receive` hands the press over
- **THEN** `Receive` ends with that error, and the press is neither acknowledged nor confirmed

#### Scenario: Pipeline: A send Telegram will never take is refused for good, and any other failed send did not arrive
- **GIVEN** a Telegram channel talking to a transport of the test
- **WHEN** `Send` is answered with `400`, with `403`, or is called with the address `abc`; and when it is answered
  with `429`, with `502`, or cannot reach Telegram
- **THEN** its error is `channel.ErrRefused` in the first three cases and is not in the last three

### Requirement: Send posts one message of a text a call
`Send` of the port `Channel` SHALL post the message numbered `part`, from zero, of the messages the platform shows
the text as, and report whether the text has a later one. A part that is not a message of the text SHALL be an
error that is `channel.ErrRefused` and names the part and the count, and nothing is posted.

#### Scenario: Pipeline: A text of two messages is sent one message a call
- **GIVEN** a Telegram channel talking to a transport of the test, and a text of forty lines of 1000 letters `a`
- **WHEN** `Send` is called with the part `0` and then with the part `1`
- **THEN** each call posts one `sendRichMessage`, the first reports a later message and the second none, and the
  Markdown of the two messages joined is the text

#### Scenario: Pipeline: A part outside the text is an error
- **GIVEN** a Telegram channel talking to a transport of the test, and a text of one message
- **WHEN** `Send` is called with the part `1`, or with the part `-1`
- **THEN** it returns the error `the platform refused the message: part <part> is not a message of a text of 1`,
  which is `channel.ErrRefused`, and posts nothing

## REMOVED Requirements

### Requirement: The port Drafts
**Reason**: Its `Draft` returned an error, and the port declared `ErrDraftLater` so that the application could tell
a draft held by the platform's limits from a draft that failed, which failed the turn. No failure of a draft is the
application's any more, so there is nothing to tell apart.
**Migration**: `A draft of the port Drafts has no outcome`. An adapter skips a draft its limits hold and logs one
that failed.
