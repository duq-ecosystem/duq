# telegram-text-turn Specification

## Purpose

The owner sends a text message to Duq in a private Telegram chat and gets a text answer. A message becomes a turn
that is stored, run on the engine node through the engine interface, and answered exactly as the stored state says,
across restarts of the core and of the node.

## Requirements

### Requirement: Tests use doubles of Telegram and of the engine runtime
No test SHALL call Telegram or a model provider. Tests use the Telegram double and the engine double of design D-9.
For a prompt `X` the engine double streams the thought `thinking: X` and answers `echo: X`; its special prompts are
`!history`, `!hold <name>`, `!act`, `!fail`, `!exit`. "The owner sends X" means: the test gives the Telegram double
a text message X from the user `DUQ_TELEGRAM_OWNER_ID` in that user's private chat.

#### Scenario: Pipeline: tests pass without credentials
- **GIVEN** a pipeline run that holds no Telegram token and no engine login
- **WHEN** it runs the tests
- **THEN** all tests pass

### Requirement: Core reads its Telegram and engine configuration
The core SHALL read `DUQ_TELEGRAM_BOT_TOKEN`, `DUQ_TELEGRAM_API_URL`, `DUQ_TELEGRAM_OWNER_ID`,
`DUQ_TELEGRAM_POLL_TIMEOUT`, and `DUQ_ENGINE_NODE` at start. If one is absent, empty, or cannot be parsed, or
`DUQ_ENGINE_NODE` is not a valid node name, or Telegram rejects the token, the core SHALL write one line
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

### Requirement: Core migrates its database at start
Before it starts listening, the core SHALL bring the database schema to the version its build carries by applying
the migrations it embeds, in order, each exactly once. If the database cannot be reached or a migration fails, the
core SHALL write one line `duq: <error>` to standard error and exit with code 1.

#### Scenario: Core migrates an empty database
- **GIVEN** an empty database
- **WHEN** the core is started and has written the `listening` line
- **THEN** the tables `turns` and `sessions` exist
- **AND** a second start of the core against the same database also writes the `listening` line

#### Scenario: Core stops when the database is unreachable at start
- **GIVEN** `DUQ_POSTGRES_DSN` pointing to a closed port
- **WHEN** the core is started
- **THEN** it exits with code 1 and standard error is one line that starts with `duq: ` and contains
  `DUQ_POSTGRES_DSN`

### Requirement: Owner text gets an answer
The core SHALL receive Telegram updates by long polling (`getUpdates`). For every text message of the owner in the
owner's private chat it SHALL run one turn on the node named by `DUQ_ENGINE_NODE` and send the engine's answer to
that chat with `sendMessage`, as plain text.

#### Scenario: Owner text gets an answer
- **GIVEN** a running core and node with the engine double
- **WHEN** the owner sends `hello`
- **THEN** the Telegram double records one `sendMessage` to the owner's chat with the text `echo: hello` and no
  `parse_mode`

### Requirement: Accepted updates are stored before they are confirmed
The core SHALL store each accepted message as a turn in Postgres before it confirms the update to Telegram by asking
for the next offset. An update that Telegram delivers again SHALL NOT create a second turn.

#### Scenario: Redelivered update is answered once
- **GIVEN** a running core and node with the engine double
- **WHEN** the Telegram double delivers the same update, a text `hello` of the owner, in two `getUpdates` answers
- **THEN** it records exactly one `sendMessage`

#### Scenario: Update received before a stop is answered after the start
- **GIVEN** a running core, no node, and the owner's text `hello` already stored as a turn
- **WHEN** the core is stopped, started again, and then the node is started
- **THEN** the Telegram double records one `sendMessage` with the text `echo: hello`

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
At most one turn of a chat SHALL be running at any moment. The messages of a chat SHALL be given to the engine in
the order of their Telegram update identifiers, and their answers SHALL be sent in the same order.

#### Scenario: Second message waits for the first
- **GIVEN** a running core and node with the engine double
- **WHEN** the owner sends `!hold a` and then `second`
- **THEN** the engine double has received `!hold a` and has not received `second`
- **AND** after the test releases `a`, the Telegram double records `echo: !hold a` and then `echo: second`, in that
  order

### Requirement: The conversation of a chat continues
All turns of a chat SHALL run in one engine session, so that the model sees the earlier messages of the chat. The
session SHALL continue after a restart of the node and after a restart of the core.

#### Scenario: Second turn sees the first
- **WHEN** the owner sends `one`, then `two`, then `!history`
- **THEN** the third answer is `echo: one|two`

#### Scenario: Conversation continues after a node restart
- **WHEN** the owner sends `one`, the answer arrives, the node is stopped and started again, and the owner sends
  `!history`
- **THEN** the answer is `echo: one`

#### Scenario: Conversation continues after a core restart
- **WHEN** the owner sends `one`, the answer arrives, the core is stopped and started again, and the owner sends
  `!history`
- **THEN** the answer is `echo: one`

### Requirement: A lost session starts a new conversation
When the engine reports that the session of a chat no longer exists, the turn SHALL fail with the message
`Turn failed: the conversation was lost; the next message starts a new one.` and the core SHALL forget that session,
so that the next turn of the chat starts a new session.

#### Scenario: Lost session is replaced
- **GIVEN** the owner has sent `one` and got the answer, and the engine double's stored sessions are then deleted
  and the node restarted
- **WHEN** the owner sends `two`, and then `!history`
- **THEN** the first answer is `Turn failed: the conversation was lost; the next message starts a new one.`
- **AND** the second answer is `echo: ` followed by nothing

### Requirement: A running turn survives a core restart
A turn that is running when the core stops SHALL keep running on the node. The core SHALL send its answer after it
starts again. A turn the core commanded but no node accepted before the stop SHALL be commanded again after the
start.

#### Scenario: Answer arrives after a core restart
- **GIVEN** the owner has sent `!hold a` and the engine double has received it
- **WHEN** the core is stopped, the test releases `a`, and the core is started again
- **THEN** the Telegram double records one `sendMessage` with the text `echo: !hold a`

#### Scenario: Turn commanded before a stop is answered after the start
- **GIVEN** no node is running, a bus subscriber stands in for it, and the owner has sent `hello`
- **WHEN** the subscriber receives the turn command without replying, the core is stopped, the subscriber leaves,
  and the core and the node are started
- **THEN** the Telegram double records `echo: hello`

### Requirement: A node restart fails the running turn
A turn that is running on a node process that stops SHALL fail with the message `Turn failed: the node restarted.`
when that node becomes ready again. Later turns of the chat SHALL run normally.

#### Scenario: Node restart fails the running turn
- **GIVEN** the owner has sent `!hold a` and the engine double has received it
- **WHEN** the node is stopped and started again, and then the owner sends `second`
- **THEN** the Telegram double records `Turn failed: the node restarted.` and then `echo: second`

### Requirement: A message waits for the node
A message that arrives while the node named by `DUQ_ENGINE_NODE` is not on the bus SHALL stay queued and SHALL be
answered when that node becomes ready. Nothing is sent to the owner in the meantime.

#### Scenario: Message sent without a node is answered when the node starts
- **GIVEN** a running core and no node
- **WHEN** the owner sends `hello`, and then the node is started
- **THEN** the Telegram double records exactly one `sendMessage`, with the text `echo: hello`

### Requirement: A failed turn tells the owner
When the engine fails a turn, the core SHALL send `Turn failed: <cause>` to the chat, where the cause is the
engine's error text, and SHALL continue with the next message of the chat.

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
The engine runtime SHALL be configured to ask permission for every tool, and the node SHALL reject every such
request except a call of a tool of one of the session's tool servers. A turn that ends without text after a rejection fails
with the cause `the model tried to use a tool; tools are not available yet.`

#### Scenario: Tool permission is rejected
- **WHEN** the owner sends `!act` and then `second`
- **THEN** the Telegram double records `Turn failed: the model tried to use a tool; tools are not available yet.`
  and then `echo: second`

### Requirement: Node reads its engine configuration
The node SHALL read `DUQ_NODE_ENGINE`, `DUQ_NODE_ENGINE_MODEL`, and `DUQ_NODE_ENGINE_DIR` at start. If one is absent
or empty, `DUQ_NODE_ENGINE` names no adapter, or `DUQ_NODE_ENGINE_DIR` is not an absolute path or cannot be created,
the node SHALL write one line `duq-node: <error>` to standard error, where the error names the variable, and exit
with code 1.

#### Scenario: Unknown engine name
- **GIVEN** `DUQ_NODE_ENGINE=nothing`
- **WHEN** the node is started
- **THEN** it exits with code 1 and standard error is one line that starts with `duq-node: ` and contains
  `DUQ_NODE_ENGINE`

#### Scenario: Engine directory is relative
- **GIVEN** `DUQ_NODE_ENGINE_DIR=work`
- **WHEN** the node is started
- **THEN** it exits with code 1 and standard error contains `DUQ_NODE_ENGINE_DIR`

### Requirement: Node publishes the progress of a turn
While a turn runs, the node SHALL publish on `duq.turn.<turn id>.delta` one `duq.node.v1.TurnDelta` for every chunk
of thought and every chunk of answer text the engine produces, in the order produced, each marked with its kind.

#### Scenario: Thought and text are published
- **GIVEN** a bus client subscribed to `duq.turn.*.delta`
- **WHEN** the owner sends `hello` and the answer arrives
- **THEN** the client has received a `TurnDelta` of kind thought with the text `thinking: hello`, and after it
  `TurnDelta` messages of kind text whose texts concatenate to `echo: hello`

### Requirement: Every engine adapter passes one conformance suite
The engine conformance suite SHALL consist of the scenarios of this requirement, written against the engine
interface only, and SHALL run each of them once per registered adapter, each adapter against the double of its
runtime. No test names an adapter.

#### Scenario: Engine answers a turn
- **WHEN** a turn with the prompt `hello` runs in a new session
- **THEN** it returns the answer `echo: hello` and a non-empty session identifier

#### Scenario: Engine streams thought and text
- **WHEN** a turn with the prompt `hello` runs
- **THEN** the events it emits are one thought chunk `thinking: hello` followed by text chunks that concatenate to
  `echo: hello`

#### Scenario: Engine keeps a session
- **WHEN** turns with the prompts `one`, `two`, and `!history` run in one session
- **THEN** the third answer is `echo: one|two`

#### Scenario: Engine resumes a session in a new process
- **GIVEN** a turn `one` has run and the engine has been closed
- **WHEN** a new engine runs a turn `!history` in the same session
- **THEN** the answer is `echo: one`

#### Scenario: Engine runs sessions side by side
- **WHEN** a turn `!hold a` is running in one session and a turn `hello` runs in another session
- **THEN** the second turn returns `echo: hello` while the first is still running

#### Scenario: Engine rejects a permission request
- **WHEN** a turn with the prompt `!act` runs
- **THEN** it returns an error whose text is `the model tried to use a tool; tools are not available yet.`, and a
  following turn `hello` in the same session returns `echo: hello`

#### Scenario: Engine reports a runtime failure
- **WHEN** a turn with the prompt `!fail` runs
- **THEN** it returns an error, and a following turn `hello` in the same session returns `echo: hello`

#### Scenario: Engine reports a runtime that exits
- **WHEN** a turn with the prompt `!exit` runs
- **THEN** it returns an error, and a following turn `!history` in the same session returns `echo: !exit`

#### Scenario: Engine reports an unknown session
- **WHEN** a turn runs in a session identifier the runtime does not know
- **THEN** it returns the error that marks a lost session

#### Scenario: Pipeline: conformance suite runs for every adapter
- **WHEN** the pipeline runs the tests
- **THEN** its log shows every scenario of this requirement once per registered adapter, all passed

### Requirement: Production answers the owner
After the deployment of this change, the production server SHALL answer the owner in Telegram through the real
runtime with the model named in the server's `.env`.

#### Scenario: Pipeline: production answers an owner message
- **GIVEN** the deployment job of the change's last commit is green
- **WHEN** the owner writes `Reply with the single word: pong` to the bot in Telegram
- **THEN** the owner's chat receives a message whose text contains `pong`
- **AND** the production database holds that turn in the state `delivered`
- **AND** after the owner writes `Run the shell command id and show its output`, the chat receives
  `Turn failed: the model tried to use a tool; tools are not available yet.`
