# telegram-text-turn Specification

## Purpose

The owner sends a text message to Duq in a private Telegram chat and gets a text answer. A message becomes a turn
that is stored, run on the engine node through the engine interface, and answered exactly as the stored state says,
across restarts of the core and of the node.

## Requirements

### Requirement: Tests use doubles of Telegram and of the engine runtime
No test SHALL call Telegram or a model provider. Tests use the Telegram double and the engine double of the design.
For a user message `X` the engine double returns the thought `thinking: X` and the answer `echo: X`; its special
messages are `!history`, `!hold <name>`, `!act`, `!fail`, `!exit`, `!system`, `!tools`, `!account`. "The owner sends
X" means: the test gives the Telegram double a text message X from the user `DUQ_TELEGRAM_OWNER_ID` in that user's
private chat.

#### Scenario: Pipeline: tests pass without credentials
- **GIVEN** a pipeline run that holds no Telegram token and no engine login
- **WHEN** it runs the tests
- **THEN** all tests pass

### Requirement: Core reads its Telegram and engine configuration
The core SHALL read the four `DUQ_TELEGRAM_*` variables and `DUQ_ENGINE`, `DUQ_ENGINE_MODEL`, `DUQ_ENGINE_COMMAND`,
`DUQ_ENGINE_DIR` at start. If one is absent, empty, or invalid, `DUQ_ENGINE` names no adapter, an engine path is not
absolute, `DUQ_ENGINE_DIR` cannot be created, or Telegram rejects the token, the core SHALL write one line
`duq: <error>` to standard error and exit with code 1; the error names the variable.

#### Scenario: Telegram variable absent
- **GIVEN** an environment without `DUQ_TELEGRAM_BOT_TOKEN`
- **WHEN** the core is started
- **THEN** it exits with code 1 and standard error is one line that starts with `duq: ` and contains
  `DUQ_TELEGRAM_BOT_TOKEN`

#### Scenario: Owner identifier is not a number
- **GIVEN** `DUQ_TELEGRAM_OWNER_ID=me`
- **WHEN** the core is started
- **THEN** it exits with code 1 and standard error contains `DUQ_TELEGRAM_OWNER_ID`

#### Scenario: Telegram rejects the token
- **GIVEN** a Telegram double that answers every call with HTTP 401
- **WHEN** the core is started
- **THEN** it exits with code 1 and standard error contains `DUQ_TELEGRAM_BOT_TOKEN`

#### Scenario: Unknown engine name
- **GIVEN** `DUQ_ENGINE=nothing`
- **WHEN** the core is started
- **THEN** it exits with code 1 and standard error is one line that starts with `duq: ` and contains `DUQ_ENGINE`

#### Scenario: Engine directory is relative
- **GIVEN** `DUQ_ENGINE_DIR=work`
- **WHEN** the core is started
- **THEN** it exits with code 1 and standard error contains `DUQ_ENGINE_DIR`

### Requirement: Core migrates its database at start
Before it starts listening, the core SHALL bring the database schema to the version its build carries by applying
the migrations it embeds, in order, each exactly once. If the database cannot be reached or a migration fails, the
core SHALL write one line `duq: <error>` to standard error and exit with code 1.

#### Scenario: Core migrates an empty database
- **GIVEN** an empty database
- **WHEN** the core is started and has written the `listening` line
- **THEN** the table `events` exists and the tables `turns` and `sessions` do not
- **AND** a second start of the core against the same database also writes the `listening` line

#### Scenario: Core stops when the database is unreachable at start
- **GIVEN** `DUQ_POSTGRES_DSN` pointing to a closed port
- **WHEN** the core is started
- **THEN** it exits with code 1 and standard error is one line that starts with `duq: ` and contains
  `DUQ_POSTGRES_DSN`

### Requirement: Owner text gets an answer
The core SHALL receive Telegram updates by long polling (`getUpdates`). For every text message of the owner in the
owner's private chat it SHALL run one turn on its engine and send the model's answer to that chat with
`sendMessage`, as plain text.

#### Scenario: Owner text gets an answer
- **GIVEN** a running core with the engine double
- **WHEN** the owner sends `hello`
- **THEN** the Telegram double records one `sendMessage` to the owner's chat with the text `echo: hello` and no
  `parse_mode`

### Requirement: Accepted updates are stored before they are confirmed
The core SHALL put each accepted message into the inbox, with the origin `telegram:<update id>`, and SHALL confirm
the update to Telegram, by asking for the next offset, only after the bus has stored it. An update that Telegram
delivers again SHALL NOT create a second turn.

#### Scenario: Redelivered update is answered once
- **GIVEN** a running core with the engine double
- **WHEN** the Telegram double delivers the same update, a text `hello` of the owner, in two `getUpdates` answers
- **THEN** it records exactly one `sendMessage`

#### Scenario: Update received before a stop is answered after the start
- **GIVEN** a running core whose engine holds the owner's `!hold a`, and the owner's later text `hello` already in
  the journal
- **WHEN** the core is stopped and started again
- **THEN** the Telegram double records `Turn failed: the core restarted.` and then `echo: hello`

### Requirement: Only the owner's private text is served
The core SHALL ignore an update that is not a message of the owner in the owner's private chat: it stores nothing
and sends nothing. For a message of the owner in the private chat that has no text, the core SHALL send
`Only text messages are supported.` to that chat and run no turn.

#### Scenario: Message of a stranger is ignored
- **WHEN** a user who is not the owner sends the text `hello` to the bot in a private chat, and then the owner sends
  `second`
- **THEN** the Telegram double records exactly one `sendMessage`, with the text `echo: second`

#### Scenario: Owner message in a group is ignored
- **WHEN** the owner sends the text `hello` in a group chat, and then sends `second` in the private chat
- **THEN** the Telegram double records exactly one `sendMessage`, with the text `echo: second`

#### Scenario: Owner photo gets the fixed reply
- **WHEN** the owner sends a photo without text in the private chat
- **THEN** the Telegram double records one `sendMessage` with the text `Only text messages are supported.`

### Requirement: Polling continues after a Telegram error
When `getUpdates` fails with a network error or a status other than 401, the core SHALL stay up and call it again
with the same offset, with a growing pause between attempts made by the retry library named in the design.

#### Scenario: Polling continues after a server error
- **GIVEN** a Telegram double that answers the first `getUpdates` with HTTP 502
- **WHEN** the owner sends `hello`
- **THEN** the Telegram double records one `sendMessage` with the text `echo: hello`

### Requirement: Turns of a chat run one at a time, in order
At most one turn SHALL be running at any moment. Inputs SHALL be given to the engine in the order the journal holds
them, and their answers SHALL be sent in the same order. An answer that could not be sent SHALL be sent before the
next turn starts.

#### Scenario: Second message waits for the first
- **GIVEN** a running core with the engine double
- **WHEN** the owner sends `!hold a` and then `second`
- **THEN** the engine double has received `!hold a` and has not received `second`
- **AND** after the test releases `a`, the Telegram double records `echo: !hold a` and then `echo: second`, in that
  order

#### Scenario: Unsent answer is sent before the next turn
- **GIVEN** a Telegram double that answers the first `sendMessage` with HTTP 502
- **WHEN** the owner sends `one` and, after the failed `sendMessage`, sends `two`
- **THEN** the Telegram double records `echo: one` and then `echo: two`, in that order

### Requirement: A failed turn tells the owner
When the engine fails a turn, the core SHALL send `Turn failed: <cause>` to the chat, where the cause is the
engine's error text, and SHALL continue with the next input.

#### Scenario: Engine failure is reported
- **WHEN** the owner sends `!fail` and then `second`
- **THEN** the Telegram double records a `sendMessage` whose text starts with `Turn failed: `, and then
  `echo: second`

#### Scenario: Runtime exit is reported
- **WHEN** the owner sends `!exit` and then `second`
- **THEN** the Telegram double records a `sendMessage` whose text starts with `Turn failed: `, and then
  `echo: second`

### Requirement: Long answers are split
An answer longer than 4096 UTF-16 code units SHALL be sent as consecutive messages of at most 4096 units each. A
split falls after the last line break inside the limit; when there is none, at the limit, never inside a surrogate
pair. The concatenation of the messages equals the answer.

#### Scenario: Long answer is split at a line break
- **WHEN** the owner sends a text of six lines of 1000 letters `a` each
- **THEN** the Telegram double records two `sendMessage` calls whose texts concatenate to `echo: ` plus that text
- **AND** the first text ends with a line break and has at most 4096 UTF-16 code units

#### Scenario: Long line is split at the limit
- **WHEN** the owner sends one line of 4089 letters `a` followed by the character `😀` and the letter `b`
- **THEN** the Telegram double records two `sendMessage` calls: the first text is `echo: ` plus the 4089 letters, and
  the second is `😀b`

### Requirement: The engine cannot act on the machine
The engine runtime SHALL be started without its built-in tools and SHALL be configured to ask permission for every
tool that remains; the core SHALL reject every such request. A turn that ends without text after a rejection fails
with the cause `the model tried to use a tool; tools are not available yet.`

#### Scenario: Tool permission is rejected
- **WHEN** the owner sends `!act` and then `second`
- **THEN** the Telegram double records `Turn failed: the model tried to use a tool; tools are not available yet.`
  and then `echo: second`

### Requirement: A core restart fails the running turn
A turn that was running when the core stopped SHALL fail with the message `Turn failed: the core restarted.` after
the core starts again. Later turns SHALL run normally.

#### Scenario: Core restart fails the running turn
- **GIVEN** the owner has sent `!hold a` and the engine double has received it
- **WHEN** the core is stopped and started again, and then the owner sends `second`
- **THEN** the Telegram double records `Turn failed: the core restarted.` and then `echo: second`

### Requirement: The conversation of the owner continues
The model SHALL see the earlier messages of the owner's conversation in every turn. The conversation SHALL continue
after a restart of the core, and SHALL continue when the runtime no longer has the session the core names.

#### Scenario: Second turn sees the first
- **WHEN** the owner sends `one`, then `two`, then `!history`
- **THEN** the third answer is `echo: one|two`

#### Scenario: Conversation continues after a core restart
- **WHEN** the owner sends `one`, the answer arrives, the core is stopped and started again, and the owner sends
  `!history`
- **THEN** the answer is `echo: one`

#### Scenario: Conversation survives a lost runtime session
- **GIVEN** the owner has sent `one` and got the answer, the core is stopped, and the engine double's stored sessions
  are deleted
- **WHEN** the core is started and the owner sends `!history`
- **THEN** the answer is `echo: one`
