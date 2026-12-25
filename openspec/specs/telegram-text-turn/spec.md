# telegram-text-turn Specification

## Purpose

The owner sends a text message to Duq in a private Telegram chat and gets a text answer. A message becomes a turn
that is stored, run on the engine node through the engine interface, and answered exactly as the stored state says,
across restarts of the core and of the node.

## Requirements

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
owner's private chat, except the start signal that `start-signal` states, it SHALL run one turn on its engine and send
the model's answer to that chat with `sendRichMessage`, as the blocks `formatted-answers` makes of it.

#### Scenario: Owner text gets an answer
- **GIVEN** a running core
- **WHEN** the owner sends `hello`
- **THEN** the owner's chat receives one rich message with the model's answer

### Requirement: Accepted updates are stored before they are confirmed
The core SHALL append each accepted message to the journal and SHALL confirm its update to Telegram, by asking for
the next offset, only after the journal has stored it. The origin SHALL be `telegram:<chat id>/<message id>` for a
message and `telegram:press/<callback query id>` for a press, never the update's identifier, which Telegram may
give again after a week without updates. An update that Telegram delivers again SHALL NOT create a second turn.

#### Scenario: Redelivered update is answered once
- **GIVEN** a running core
- **WHEN** Telegram delivers the same update, a text `hello` of the owner, in two `getUpdates` answers
- **THEN** the owner receives exactly one answer, and the journal holds one `input.received` with the origin of that
  message

#### Scenario: Update received before a stop is answered after the start
- **GIVEN** a running core whose engine is working on a turn of the owner's text `first`, and the owner's later text
  `hello` already in the journal
- **WHEN** the core is stopped and started again
- **THEN** the owner receives the answer to `first` and then the answer to `hello`, each once, and no
  `Turn failed` message

#### Scenario: Pipeline: Two messages that arrive under one update identifier are two inputs
- **GIVEN** a Telegram channel whose polls deliver update `7` with message `41` of chat `5`, and later update `7`
  again with message `42` of chat `5`
- **WHEN** `Receive` takes both
- **THEN** it hands over the identifiers `5/41` and `5/42`

#### Scenario: A message is stored under its chat and its number
- **GIVEN** the production installation
- **WHEN** the owner sends `hello`, and the table `events` is read with `psql`
- **THEN** the `origin` of its `input.received` is `telegram:<chat id>/<message id>`

### Requirement: Polling continues after a Telegram error
When a `getUpdates` of the receiving or of the pairing fails with a network error or a status other than those of a
rejected token, the adapter SHALL call it again with the same parameters, with a growing pause between attempts made
by the retry library named in the design, in the one function that calls `getUpdates`; the core stays up. A
`getUpdates` whose token Telegram rejects SHALL end either with an error that names the channel's credential.

#### Scenario: Polling continues after a server error
- **GIVEN** a running core whose `getUpdates` call has failed with a network error or a server error of Telegram
- **WHEN** the owner sends `hello`
- **THEN** the owner receives the answer to `hello`

#### Scenario: Pipeline: A failed poll of the receiving is asked again from the same offset
- **GIVEN** a Telegram whose first `getUpdates` fails with a server error and whose second delivers a message
- **WHEN** `Receive` runs
- **THEN** it asks again after a pause with the parameters of the failed call, and hands the message over

#### Scenario: Pipeline: A failed poll of the pairing is asked again
- **GIVEN** a Telegram whose first `getUpdates` fails with a server error and whose second delivers a private
  message with the code
- **WHEN** `Paired` is called with that code
- **THEN** it asks again after a pause with the parameters of the failed call, and returns the sender

#### Scenario: Pipeline: A failed confirmation of the pairing is asked again
- **GIVEN** a Telegram that delivers a private message with the code and fails the next `getUpdates` with a server
  error
- **WHEN** `Paired` is called with that code
- **THEN** it asks for the one update past that message again after a pause, and returns the sender

#### Scenario: Pipeline: A rejected token ends the pairing
- **GIVEN** a Telegram that answers `getUpdates` with the status 401 or 404
- **WHEN** `Paired` is called
- **THEN** it returns an error that names the channel's credential, after one call

### Requirement: A failed turn tells the owner
When the engine fails a turn, the core SHALL send `Turn failed: <cause>` to the chat, where the cause is the
engine's error text, and SHALL continue with the next input.

#### Scenario: Engine failure is reported
- **WHEN** the engine fails the turn of the owner's message, and then the owner sends `second`
- **THEN** the owner receives a message that starts with `Turn failed: `, and then the answer to `second`

#### Scenario: Runtime exit is reported
- **WHEN** the engine's runtime exits during the turn of the owner's message, and then the owner sends `second`
- **THEN** the owner receives a message that starts with `Turn failed: `, and then the answer to `second`

### Requirement: Long answers are split
A text whose Markdown is longer than 32768 UTF-16 code units, the limit of a rich message's text, SHALL be sent as
consecutive rich messages of at most 32768 units each. A cut falls after the last line break inside the limit; when
there is none, at the limit, never inside a surrogate pair. The concatenation of the messages' Markdown equals the
text, but for the fences a split keeps a code block by.

#### Scenario: Long answer is split at a line break
- **WHEN** the model's answer is forty lines of 1000 letters `a` each
- **THEN** the owner receives two messages whose texts concatenate to that answer
- **AND** the first text ends with a line break and has at most 32768 UTF-16 code units

#### Scenario: Long line is split at the limit
- **WHEN** the model's answer is one line of 32767 letters `a` followed by the character `😀` and the letter `b`
- **THEN** the owner receives two messages: the first is the 32767 letters, and the second is `😀b`

### Requirement: The engine cannot act on the machine
The engine runtime SHALL be started without its built-in tools and configured to ask permission for any built-in tool
that remains; the adapter SHALL reject every built-in tool request and allow only Duq's MCP bridge (`duq`), whose calls
pass through the approval gate. A rejection SHALL NOT fail the turn: the model is told and answers; a turn that then
ends without text SHALL fail as every turn without text does, with `the engine returned no text.`

#### Scenario: Tool permission is rejected
- **WHEN** the runtime asks permission to use a built-in tool during the turn of the owner's message, the turn ends
  without text, and then the owner sends `second`
- **THEN** the owner receives `Turn failed: the engine returned no text.` and then the answer to `second`

### Requirement: The conversation of the owner continues
The model SHALL see the earlier messages of the owner's conversation in every turn. The conversation SHALL continue
after a restart of the core, and SHALL continue when the runtime no longer has the session the core names.

#### Scenario: Second turn sees the first
- **WHEN** the owner sends `My word is tea.` and, after its answer, `What is my word?`
- **THEN** the second answer contains `tea`

#### Scenario: Conversation continues after a core restart
- **WHEN** the owner sends `My word is tea.`, the answer arrives, the core is stopped and started again, and the owner
  sends `What is my word?`
- **THEN** the answer contains `tea`

#### Scenario: Conversation survives a lost runtime session
- **GIVEN** the owner has sent `My word is tea.` and got the answer, the core is stopped, and the sessions the
  runtime stored are deleted
- **WHEN** the core is started and the owner sends `What is my word?`
- **THEN** the answer contains `tea`

### Requirement: Core stops when Telegram cannot be asked at start
When the core's `getMe` at start fails for a reason other than a rejected token, the core SHALL write one line
`duq: telegram getMe: <error>` to standard error and exit with code 1.

#### Scenario: Core stops when Telegram cannot be asked at start
- **GIVEN** `DUQ_TELEGRAM_API_URL` pointing to a port nothing listens on
- **WHEN** the core checks the token at start
- **THEN** the check fails with an error that starts with `telegram getMe: `, which the core writes as
  `duq: <error>` before it exits with code 1

### Requirement: A failed turn stays in the context as it was answered
The context of every later model call SHALL hold, after the owner's message of a failed turn, the core's note as a
user message: `[the turn of the message above failed before it produced an answer: "<error>". The core sends the
owner "Turn failed: <error>" instead of an answer; no answer is owed for that message]`, both in Go's quoted form,
and no `Turn failed: <error>` as a message of the assistant. The call after a failed turn SHALL start an engine
session from the context.

#### Scenario: Message after a failed turn is answered
- **GIVEN** a turn of the owner's message `write a long story` that failed with the engine's time limit
- **WHEN** the owner sends `Reply with the one word: ok`
- **THEN** the owner is sent `ok`

#### Scenario: Session of a failed turn is not continued
- **GIVEN** an engine with sessions, and a turn of the owner's message that failed with the engine's time limit
- **WHEN** the owner sends the next message
- **THEN** the `model.replied` of that turn names another session than the `model.replied` before the failed turn

#### Scenario: Duq does not take a failed turn for an answer that was not delivered
- **GIVEN** the production installation, whose owner received `Turn failed: ` for a message
- **WHEN** the owner then asks Duq `What happened to my last message?`
- **THEN** the answer says that the turn failed and why, and that the owner was shown `Turn failed: …` in place of an
  answer; it does not say that an answer was written and then lost in delivery: that it failed to send, could not be
  sent, or was sent and did not reach the owner

#### Scenario: Pipeline: The context holds a failed turn as the core's note
- **GIVEN** an engine that answers `first`, fails `second` with `the model did not answer in time`, and answers `third`
- **WHEN** the owner sends the three messages
- **THEN** the third model call is given, in a new session, `first`, its answer, `second`, the user message `[the turn
  of the message above failed before it produced an answer: "the model did not answer in time". The core sends the
  owner "Turn failed: the model did not answer in time" instead of an answer; no answer is owed for that message]`,
  and `third`

### Requirement: No error holds the bot token
The text of an error of a call to Telegram, in the log, on standard error and in the journal, SHALL hold `<token>`
in place of the bot's token.

#### Scenario: Error of an unreachable Telegram does not hold the token
- **GIVEN** a configuration whose `DUQ_TELEGRAM_API_URL` names an address nothing listens on
- **WHEN** the core starts
- **THEN** it exits with code 1, and its standard error names the address with `<token>` and does not hold the token

### Requirement: A textless message is answered after the owner check

A channel SHALL hand a private message without text to the application with an empty text. The application SHALL
answer it `Only text messages are supported.` when its sender is the owner, and with the stranger's reply otherwise,
and SHALL store nothing of it.

#### Scenario: Pipeline: A stranger's textless message gets the stranger's reply

- **WHEN** a sender who is not the owner hands over a message without text
- **THEN** the sender is sent `This is a private assistant. It does not talk to strangers.`, and the journal holds
  nothing

#### Scenario: Pipeline: The owner's textless message gets the fixed reply

- **WHEN** the owner hands over a message without text
- **THEN** the owner is sent `Only text messages are supported.`, and the journal holds nothing

#### Scenario: The owner's photo is answered by the fixed reply as before

- **WHEN** the owner sends a photo without text in the private chat, and then `second`
- **THEN** the owner receives `Only text messages are supported.`, and then exactly one answer, to `second`

### Requirement: A split keeps a code block
A fenced code block that a cut falls in SHALL be closed by its fence at the end of the message and opened again, with
its language, at the start of the next, both within the limit. A mark of another kind that a cut falls in is not
carried over.

#### Scenario: A code block cut by a split is a code block in both messages
- **WHEN** the model's answer is a fenced code block of forty lines of 1000 letters `a` each
- **THEN** the owner receives two messages, each one code block, whose lines together are the forty lines

### Requirement: The core names the variable it cannot start with
The core SHALL read at start `DUQ_DEFAULT_CHANNEL`, every variable of the channel adapter it names, `DUQ_ENGINE`,
and `DUQ_ENGINE_ADDR` for an engine with a runtime; `duq engine` SHALL read `DUQ_ENGINE`, `DUQ_ENGINE_COMMAND` and
`DUQ_ENGINE_DIR`. If one is absent or invalid, or the channel rejects the kept credential, the program SHALL write
one line `duq: <error>` to standard error and exit with code 1; the error names the variable or the credential.

#### Scenario: Telegram variable absent
- **GIVEN** an environment without `DUQ_TELEGRAM_API_URL`
- **WHEN** the core is started
- **THEN** it exits with code 1 and standard error is one line that starts with `duq: ` and contains
  `DUQ_TELEGRAM_API_URL`

#### Scenario: Telegram rejects the token
- **GIVEN** a store of secrets holding, for the channel `telegram`, a token of the bot's format that Telegram rejects
- **WHEN** the core is started
- **THEN** it exits with code 1 and standard error is one line that starts with `duq: ` and names the credential of
  the channel `telegram`

#### Scenario: Unknown engine name
- **GIVEN** `DUQ_ENGINE=nothing`
- **WHEN** the core is started, and `duq engine` is started
- **THEN** each exits with code 1 and standard error is one line that starts with `duq: ` and contains `DUQ_ENGINE`

#### Scenario: Engine directory is relative
- **GIVEN** `DUQ_ENGINE=claude` and `DUQ_ENGINE_DIR=work`
- **WHEN** `duq engine` is started
- **THEN** it exits with code 1 and standard error contains `DUQ_ENGINE_DIR`

#### Scenario: Pipeline: Engine address absent
- **GIVEN** `DUQ_ENGINE=claude` and an environment without `DUQ_ENGINE_ADDR`
- **WHEN** the core is started
- **THEN** it exits with code 1 and standard error contains `DUQ_ENGINE_ADDR`

### Requirement: An interrupted turn is run again after a restart
A turn that was running when the core stopped SHALL be run again after the core starts: the owner SHALL receive the
answer to its message, once, and no message that the turn failed. The start SHALL append nothing for that turn; its
model call SHALL name no engine session and carry the context of the journal. Later turns SHALL run normally.

#### Scenario: Core restart runs the interrupted turn again
- **GIVEN** the owner has sent `first` and the engine is working on its turn
- **WHEN** the core is stopped and started again, and then the owner sends `second`
- **THEN** the owner receives the answer to `first` and then the answer to `second`, each once
- **AND** the journal holds one `turn.started` and one `turn.finished` without an error for the turn of `first`

#### Scenario: Pipeline: An interrupted turn is given to the engine again without a session
- **GIVEN** a journal that holds an answered turn whose `model.replied` names the session `s1`, and after it an
  `input.received` with its `turn.started` and no `turn.finished`
- **WHEN** the agent starts and runs
- **THEN** the engine is called once, with an empty session and the messages of both turns, and the journal gains
  `model.replied`, `turn.finished` and `answer.delivered` of the open turn and no second `turn.started`

### Requirement: telegram-text-turn is built of these packages
The capability SHALL be built of `internal/agent`, the application that moves an input into the journal, runs the
turns and delivers the answers; the ports it is given (`channel`, `engine`, `identity`, `journal`, `tools`,
`command`); their adapters, stated by their own capabilities; `internal/migrations`, the schema; and `cmd/duq`, the
one place that builds the application from adapters.

#### Scenario: Pipeline: Only the composition root builds the application
- **WHEN** `golangci-lint run` runs in the pipeline
- **THEN** it passes, and a non-test file outside `cmd/duq` that imports `internal/agent` fails it

### Requirement: The package internal/agent imports ports only
`internal/agent` SHALL import the standard library (except `net`, `net/http`, `os`, `os/exec`, `database/sql`,
`syscall`), `internal/dialog`, `internal/approval`, `internal/said`, `internal/toolschema`, the port packages
(`internal/engine`, `internal/channel`, `internal/command`, `internal/identity`, `internal/journal`, `internal/tools`),
and `golang.org/x/sync/errgroup` only. Only `cmd/duq` SHALL import `internal/agent`.

#### Scenario: Pipeline: The import rules of the application hold
- **WHEN** `golangci-lint run` runs in the pipeline
- **THEN** it passes, and a non-test file of `internal/agent` that imports any other package of this module, or one
  of the six refused packages of the standard library, fails it

### Requirement: The application is made of parts with one duty each
`internal/agent` SHALL hold one part per duty, one file each: `ledger.go`, the one appender of the journal and its
fold; `intake.go`, the owner check of everything inbound; `turns.go`, the turn loop and the delivery; `events.go`,
every event's stored form and fold; `context.go`, what the model is given; `notice.go`; `agent.go`, which builds,
starts and runs them; and the files the other capabilities of this package state. No part but the ledger SHALL
read a field of `state` or `ledger`.

#### Scenario: Pipeline: A repeated origin is kept once by the ledger
- **GIVEN** an agent whose journal holds the `input.received` with the origin `telegram:7`
- **WHEN** the channel hands over the owner's message `7` again
- **THEN** handing it over succeeds, the journal holds one `input.received` of that origin, and no turn starts

### Requirement: The application is built by agent.New
`agent.New` SHALL return the application of its parts and reach nothing outside them. Every error it fails with SHALL
begin with `agent: `: `agent: no <field>` for an absent `Log`, `Engine`, `Gate`, `Tools`, `Journal`, `Identity` or
`Version.Notes`, `agent: two channels named "<name>"`, `agent: the default channel "<name>" is not one of its
channels`, `agent: the default channel <name> does not support approvals`, and `agent: two commands named "<name>"`.

#### Scenario: Pipeline: The agent is not built without a required part
- **GIVEN** the parts of an agent, each of `Log`, `Engine`, `Gate`, `Tools`, `Journal`, `Identity`, `Version.Notes`
  absent in turn
- **WHEN** `agent.New` is called
- **THEN** it fails each time with `agent: no ` followed by the name of the absent field

### Requirement: The application is started, run and told by three methods
`Start` SHALL find the owner and read the journal; it fails with `no owner is
paired; run the install command on the server` or `the owner has no account in the default channel <name>`.
`Run` SHALL serve until its context ends and return the first error of its parts.
`Notify` SHALL tell the application a notice. The application SHALL offer no method that sends the owner a text
past the journal: `Tell` is removed.

#### Scenario: Pipeline: A core without an owner does not start
- **GIVEN** an identity without an owner
- **WHEN** `Start` is called
- **THEN** it fails with `no owner is paired; run the install command on the server`, and the journal holds nothing

#### Scenario: Pipeline: A text told before the start is refused
- **GIVEN** an agent built by `agent.New` whose `Start` was not called
- **WHEN** `Notify` is called with `hello`
- **THEN** it fails with `agent: not started`, the journal holds nothing, and the channel is sent nothing

### Requirement: Only the runner turns an ended context into a stop
A part of `internal/agent` SHALL return the error of a port as it is and SHALL nowhere ask whether its context has
ended. `Run` alone SHALL decide the stop of the core, by what an error is: it returns nil for a part that ended with
the error of the ended context, and returns every other error, also one that comes after the stop. What the stop cut
short SHALL leave nothing in the journal, which appends nothing in an ended context. One method of the turns SHALL
write a failed turn.

#### Scenario: Pipeline: A stop during a model call leaves the turn open
- **GIVEN** an agent whose engine is working on the turn of the owner's `first`
- **WHEN** the context of `Run` ends and the engine's call returns the context's error
- **THEN** `Run` returns nil, and the journal holds the `turn.started` of that turn and no `turn.finished`

#### Scenario: Pipeline: An error that is not the stop is the error of Run after the stop too
- **GIVEN** an agent whose engine is working on a turn, and a journal that refuses every append with the error `E`
  from the moment the context of `Run` ends
- **WHEN** the context of `Run` ends and the engine's call returns the context's error
- **THEN** `Run` returns `E`

#### Scenario: A core stopped during a turn answers after its start
- **GIVEN** the production installation
- **WHEN** the owner sends `Write a story of about 300 words about a duck.` and the core is restarted while the draft
  grows
- **THEN** after the start the owner receives the story once and no `Turn failed`, and the journal holds one
  `turn.finished` of that turn, without an error

### Requirement: What telegram-text-turn stores
The capability SHALL store the conversation in the table `events` and nowhere else: one row per event, appended,
never changed or deleted; `turn` names the `seq` of the turn's `input.received`, and `origin`, unique, is
`<channel>:<message id>` of an input. `data` is `json`, not `jsonb`: it keeps the text the core wrote, and `jsonb`
refuses a text that holds the escape `\u0000`. The table exists because the journal is the single source of truth
of the conversation (`A-6`). It keeps no secret.

#### Scenario: Core creates the table of the journal
- **GIVEN** an empty database
- **WHEN** the core has started
- **THEN** the database holds the table `events` as `0001_schema.sql` declares it and `0003_events_json.sql` changes
  it:

```sql
CREATE TABLE events (
    seq        bigint      GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    turn       bigint      REFERENCES events (seq),
    type       text        NOT NULL,
    origin     text        UNIQUE,
    data       json        NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);
```

#### Scenario: The journal of an existing installation keeps its rows as json
- **GIVEN** the production installation, whose table `events` holds rows written while `data` was `jsonb`
- **WHEN** the new version is deployed, and `\d events` and the latest rows are read with `psql`
- **THEN** the column `data` has the type `json`, the count of rows is the count before the deployment, and the
  owner's next message is answered

#### Scenario: Pipeline: An event that holds the escape of the zero character is appended and read back
- **GIVEN** the journal of Postgres
- **WHEN** an event whose `data` is `{"content":"a\u0000b"}` is appended, and the journal is read
- **THEN** the append succeeds, and the event read holds that `data`

### Requirement: The events of a turn have these stored forms
An answered turn SHALL leave, in this order, `input.received`, `turn.started`, `model.replied`, `turn.finished`,
`answer.delivered`; a message that joined another turn, `input.received` and `turn.joined`. Their `data` SHALL be the
JSON of structs declared in `internal/agent/events.go`, which hold no type of another package but `dialog.Message` and
`dialog.Usage`. An event of a type the fold does not know, or of a turn that is not open, SHALL stop the start with an
error that names its `seq`.

#### Scenario: A turn is stored as five events
- **GIVEN** a running core and the journal's latest row
- **WHEN** the owner sends `hello` and the answer arrives
- **THEN** the table `events` holds five new rows of that turn whose `data` are, by ascending `seq`:

```json
{"kind":"message","channel":"telegram","address":"<chat>","user":"<owner>","message":{"role":"user","parts":[{"type":"text","content":"hello"}]}}
{}
{"message":{"role":"assistant","parts":[{"type":"text","content":"<answer>"}]},"usage":{"input_tokens":1,"output_tokens":1,"cache_read_input_tokens":0},"session":"<session>","engine":"<engine>"}
{}
{}
```

- **AND** the `data` of the `turn.finished` of a failed turn is `{"error":"<cause>"}`
- **AND** the `data` of a `turn.joined` is `{"into":<seq>}`, the `seq` of the `input.received` of the turn that took it

### Requirement: The configuration of telegram-text-turn
`internal/agent` SHALL read no variable: `cmd/duq` reads `DUQ_DEFAULT_CHANNEL`, a string, and gives it as
`Parts.DefaultChannel`. The core SHALL refuse it when it is absent or empty, by the reader of
`internal/environment`, and when no channel adapter has that name, with
`DUQ_DEFAULT_CHANNEL: unknown channel "<name>": one of <the names, sorted>`. It has no default in code.

#### Scenario: Pipeline: An unknown default channel stops the core
- **GIVEN** `DUQ_DEFAULT_CHANNEL=nothing`
- **WHEN** the core is started
- **THEN** it exits with code 1 and standard error contains
  `DUQ_DEFAULT_CHANNEL: unknown channel "nothing": one of telegram`

### Requirement: The libraries of telegram-text-turn
`internal/agent` SHALL use the standard library, `encoding/json` for the stored forms, `log/slog` for its log
lines, `embed` for its texts, and `golang.org/x/sync/errgroup` for the start of the parts in `Run` and their first
error. Written by hand, on purpose: the fold of the journal, which is the application itself.

#### Scenario: Pipeline: The application imports no library but errgroup
- **WHEN** `golangci-lint run` runs in the pipeline
- **THEN** it passes, and a non-test file of `internal/agent` that imports a module other than this one and
  `golang.org/x/sync` fails it

### Requirement: Turns run one at a time, and no send stops the core
At most one `Default` turn SHALL be running at any moment. `start` SHALL buffer `t.messages`, `joined` SHALL append to the target turn's `t.messages`, and `reply` (or `finish` on failure) SHALL flush `t.messages` atomically into `s.context` so concurrent `kind="talk"` completions preserve completion-time chronology. `summarising` and `compact` SHALL slice `s.context` in slice order (`lastIdxOf(d.Through)+1`).

#### Scenario: Second message waits for the first
- **GIVEN** a running core
- **WHEN** the owner sends a message whose answer takes the model a while, and then `second`, which comes after the
  model has read all it reads in that turn and before the answer arrives
- **THEN** the `turn.started` of `second` follows the `turn.finished` of the first message in the journal
- **AND** the owner receives the answer to the first message and then the answer to `second`, in that order

#### Scenario: Pipeline: An answer the journal holds unsent is sent at the start
- **GIVEN** a journal with a finished turn of the owner's `one` without `answer.delivered`
- **WHEN** the agent starts and runs, and the owner then sends `two`
- **THEN** the channel is sent the answer to `one` and then the answer to `two`, and the journal holds one
  `answer.delivered` of each

#### Scenario: Pipeline: Concurrent talk turn preserves completion-time chronology and safe compaction
- **GIVEN** a `Default` turn in flight while a `kind="talk"` turn commits via `CommitTalk`
- **WHEN** the `Default` turn finishes and `compact` runs through the `talk` turn
- **THEN** `s.context` holds the `talk` exchange before the `Default` exchange in completion order, and `compact` removes only entries up to the compacted index without dropping later turns

### Requirement: Only the owner's private messages are served
The core SHALL ignore updates other than private messages and private `callback_query` presses. Through `identity`,
the owner's texts and presses SHALL be served; a stranger's message SHALL get
`This is a private assistant. It does not talk to strangers.` unstored, and a stranger's press SHALL be ignored
unstored.

#### Scenario: Pipeline: Message of a stranger gets the stranger's reply
- **GIVEN** a core whose owner is known in the channel in memory `example` as `4242`
- **WHEN** the channel hands over the text `hello` of the sender `41`, and then the text `second` of the owner
- **THEN** the channel is sent `This is a private assistant. It does not talk to strangers.` to `41`, then one answer
  to `4242`, and nothing else
- **AND** the journal holds one new `input.received`, the one of `second`

#### Scenario: Owner message in a group is ignored
- **WHEN** the owner sends the text `hello` in a group chat, and then sends `second` in the private chat
- **THEN** the group receives nothing, and the owner receives exactly one answer, to `second`

#### Scenario: Owner photo gets the fixed reply
- **WHEN** the owner sends a photo without text in the private chat
- **THEN** the owner receives `Only text messages are supported.` and the journal holds no turn of it

#### Scenario: Pipeline: Telegram channel sends an approval card, receives the button callback and clears the buttons
- **GIVEN** a Telegram channel talking to a round-tripper transport
- **WHEN** `SendApproval` is called for approval `7-1`, `Receive` takes a private `callback_query` pressing `Approve` on
  `7-1`, and `ResolveApproval` is called for the card's message
- **THEN** `SendApproval` posts a message with inline buttons `Approve` (`ap:7-1:1`) and `Reject` (`ap:7-1:0`),
  `Receive` hands an `Inbound` whose `Press` is the `ApprovalPress` of `7-1`, approved, to `accept` and calls
  `answerCallbackQuery` only after `accept` returns nil, and `ResolveApproval` edits the message removing the inline
  keyboard

### Requirement: A reply of the core that cannot be sent is logged
A failed core reply (`reply not sent`) SHALL be logged. A stranger's failed reply starts no turn and stores nothing. A
failed owner `Only text messages are supported.` reply SHALL append `input.received` (`notice`, origin
`failure:<channel>:<id>`). A failed command reply while the core runs SHALL append `fault.noted` (`the reply of the
command /<name> to your owner`); one cut short by stop SHALL NOT be logged or noted.

#### Scenario: Pipeline: A stranger's reply that cannot be sent is logged and the message is handled
- **GIVEN** an agent whose owner is known in its channel as `4242`, and a channel whose sends fail with the error `E`
- **WHEN** the channel hands over the text `hello` of the sender `41`
- **THEN** handing it over returns nil, the log holds one error `reply not sent` with `E`, the journal holds
  nothing, the engine is not called, and `Run` has not returned

#### Scenario: Pipeline: A fixed reply that cannot be sent is logged and the message is handled
- **GIVEN** an agent and a channel whose first send fails with the error `E` and sends after it succeed
- **WHEN** the channel hands over the owner's message without text
- **THEN** handing it over returns nil, the log holds one error `reply not sent` with `E`, the journal holds an
  `input.received` of the kind `notice` with origin `failure:<channel>:<message id>`, and the engine is called once
  with `The reply "Only text messages are supported." to a message of your owner without text was not sent: "E"`

#### Scenario: Pipeline: A command's reply that cannot be sent is logged and the message is handled
- **GIVEN** an agent with a command `engine` that replies, and a channel whose first send fails with the error `E`
- **WHEN** the channel hands over the owner's `/engine`
- **THEN** the command ran once, handing the message over returns nil, the log holds one error `reply not sent` with `E`,
  the journal holds `fault.noted` with action `the reply of the command /engine to your owner`, and the model is called
  with `[failed: the reply of the command /engine to your owner: "E"]`

#### Scenario: A restart in the middle of a command logs no error
- **GIVEN** the production installation
- **WHEN** the owner sends `/connect` with the address of a server that answers nothing, and
  `docker compose restart duq` is run before the reply
- **THEN** the log of the core that stopped holds no line of the level `ERROR` from the command on, and the owner
  receives the reply to `/connect` once, from the core that started

#### Scenario: Pipeline: A command's reply the stop cut short is not logged
- **GIVEN** the agent running with the recording command `probe`, on a channel whose every send waits for the end of
  its context and returns its error
- **WHEN** the channel hands over the owner's `/probe`, and the context of the run ends
- **THEN** `Run` returns nil, the log holds no line of the level `ERROR`, and the journal holds of the command its
  `input.received` alone

#### Scenario: Pipeline: A command's reply that fails in an ended context of its own is logged while the core runs
- **GIVEN** the agent running with the command `probe`, which replies in a context of its own that has ended, on a
  channel whose every send waits for the end of its context and returns its error
- **WHEN** the channel hands over the owner's `/probe`
- **THEN** the log holds one error `reply not sent` with `context canceled`, and the journal holds the
  `answer.withheld` of the command

#### Scenario: Pipeline: A stranger's reply the stop cut short is logged
- **GIVEN** an agent whose owner is known in its channel as `4242`, on a channel whose every send waits for the end
  of its context and returns its error
- **WHEN** the channel hands over the text `hello` of the sender `41`, and the context of the run ends
- **THEN** handing it over returns nil, and the log holds one error `reply not sent` with `context canceled`

### Requirement: A press is confirmed whatever its acknowledgement answers
A press that the application accepted SHALL be confirmed to Telegram whatever `answerCallbackQuery` answers: the
press is in the journal, and the acknowledgement only stops the button's spinner. A failed acknowledgement SHALL be
logged as the error `telegram press not acknowledged`.

#### Scenario: Pipeline: A press acknowledged too late is still taken
- **GIVEN** a Telegram channel whose `answerCallbackQuery` is refused with `400` and the description
  `Bad Request: query is too old and response timeout expired or query ID is invalid`
- **WHEN** `Receive` takes update `55`, a private `callback_query` pressing `Approve` on `7-1`
- **THEN** the press is handed to `accept` once, `Receive` does not fail, and the next poll asks from offset `56`

#### Scenario: Pipeline: A press whose acknowledgement fails is confirmed and the failure logged
- **GIVEN** a Telegram channel whose `answerCallbackQuery` is refused with `500`
- **WHEN** `Receive` takes update `55`, a private `callback_query` pressing `Approve` on `7-1`
- **THEN** `Receive` does not fail, the log holds one error `telegram press not acknowledged`, and the next poll asks
  from offset `56`

### Requirement: An answer that cannot be sent is told to the model
A failed send of a turn's outcome SHALL be appended as `send.failed` closing the turn, and logged as `answer not
delivered`. The next model call SHALL carry how many messages arrived, the failure kind and quoted error in the latest
`model.replied` session. If no turn is open after it, a failure turn SHALL start. A send cut short by stop appends and
logs nothing.

#### Scenario: Pipeline: An answer that cannot be sent closes its turn and the next turn runs
- **GIVEN** an agent whose channel refuses the send of the answer to the owner's `one` for good with the error
  `the platform refused the message: no such chat`, and sends after it succeed
- **WHEN** the owner sends `one` and then `two` are already in the journal when the send of `one` fails
- **THEN** `Run` has not returned, the journal holds `send.failed` with
  `{"error":"the platform refused the message: no such chat","refused":true}` as the last event of the turn of
  `one`, and no `answer.delivered` and no `answer.undelivered` of it, the log holds one error `answer not
  delivered`, the engine's call for `two` holds, after the assistant's answer to `one`, the user message `[send
  failed: 0 of the messages of the answer above, or of the text sent instead of one, reached the owner; the
  platform refused the next for good: "the platform refused the message: no such chat"]`, there is no turn of the
  origin `failure:`, and the owner is sent the answer to `two`

#### Scenario: Pipeline: An answer that did not arrive closes its turn and is told at the next call
- **GIVEN** an agent whose channel fails the send of the answer to the owner's `one` once with the error `E`, which is
  not `channel.ErrRefused`, and sends after it succeed, and whose first `model.replied` names the session `s1`
- **WHEN** the owner sends `one` and no other input is in the journal
- **THEN** the engine is called a second time without an input of the owner, with the session `s1` and messages that
  hold, after the assistant's answer to `one`, the user message `[send failed: 0 of the messages of the answer above,
  or of the text sent instead of one, reached the owner; the next did not arrive and may or may not have been posted:
  "E"]` and the failure wake-up notice; and what the engine answers is sent to the owner

#### Scenario: Pipeline: The model is told of the answer that was not delivered
- **GIVEN** a journal whose turn of `one` ends with `answer.undelivered` holding the error `E`, and whose latest
  `model.replied` names the session `s1`
- **WHEN** the agent starts and runs, and the owner sends `two`
- **THEN** the first start calls the engine for the untold `answer.undelivered` with the session `s1` and messages that
  hold, after the assistant's answer to `one`, the user message `[send failed: 0 of the messages of the answer above,
  or of the text sent instead of one, reached the owner; the platform refused the next for good: "E"]`

#### Scenario: Pipeline: A send cut short by the stop leaves the turn to the next start
- **GIVEN** an agent whose channel holds the send of an answer
- **WHEN** the context of `Run` ends and the send returns the context's error
- **THEN** `Run` returns nil, the journal holds none of `answer.delivered`, `answer.undelivered` and
  `send.failed` of that turn, and the log holds no `answer not delivered`

### Requirement: A long answer is continued from the message that was not sent
The core SHALL send an answer one message at a time and append `answer.part`, with the data `{}`, after each
message that has a later one; `answer.delivered` follows the last. After a start the core SHALL send an unfinished
answer whose turn is open beginning with the message after the last `answer.part`, never with the first. Only the
message that was on its way when the core stopped may arrive twice.

#### Scenario: Pipeline: An answer of three messages is recorded message by message
- **GIVEN** an agent whose channel shows the model's answer as three messages
- **WHEN** the owner sends `one` and the answer is delivered
- **THEN** the channel is sent the messages `0`, `1` and `2` of the answer once each, and the turn's journal ends
  with `answer.part`, `answer.part`, `answer.delivered`

#### Scenario: Pipeline: A start continues an answer from the message after the last recorded one
- **GIVEN** a journal with a finished turn whose answer the channel shows as three messages, followed by one
  `answer.part` and no `answer.delivered`
- **WHEN** the agent starts and runs
- **THEN** the channel is sent the messages `1` and `2` of the answer and not the message `0`, and the journal gains
  `answer.part` and `answer.delivered`

#### Scenario: Pipeline: A failed message of a long answer tells the model how many arrived
- **GIVEN** an agent whose channel shows the answer as three messages and fails the send of the message `1` with
  the error `E`, which is not `channel.ErrRefused`
- **WHEN** the owner sends `one` and then `two`
- **THEN** the turn of `one` ends with `answer.part`, `send.failed`, the channel was sent the messages `0` and `1`
  of its answer once each and never the message `2`, and the engine's call for `two` holds `[send failed: 1 of the
  messages of the answer above, or of the text sent instead of one, reached the owner; the next did not arrive and
  may or may not have been posted: "E"]`

#### Scenario: A long answer leaves one answer.part before its answer.delivered
- **GIVEN** the production installation
- **WHEN** the owner asks for forty lines of 1000 letters `a` each, and the answer arrives as two messages
- **THEN** the turn's rows of the table `events` end with one `answer.part` whose `data` is `{}` and then
  `answer.delivered`

### Requirement: Notify appends a notice to the journal
`Notify` SHALL append the text as an input of the kind `notice` (`input-types`) and return the journal's error;
before `Start`, `agent: not started`.

#### Scenario: Pipeline: A notice the journal refuses is the error of Notify
- **GIVEN** a started agent whose journal fails every append with `E`
- **WHEN** `Notify` is called with `hello`
- **THEN** it returns `E`, and the channel is sent nothing

### Requirement: A finished turn whose answer was not sent keeps the session at a start
A start SHALL drop the engine session only for a turn that was running when the core stopped. A turn the journal
holds finished, whose answer was not yet sent, SHALL leave the session as its `model.replied` names it: its answer
is sent, and the next turn's model call names that session.

#### Scenario: Pipeline: A start on a finished turn whose answer was not sent keeps the session
- **GIVEN** a journal that holds the turn of `first` with its `turn.started`, a `model.replied` of the answer `one`
  in the session `kept`, its `turn.finished`, and no event of its answer
- **WHEN** the agent starts and the owner sends `second`
- **THEN** the owner is sent `one` and then the answer to `second`, and the engine is called once, in the session
  `kept`, with `first`, `one` and `second`

### Requirement: An approval card is one message
An approval card SHALL be one message, sent by one `sendRichMessage` as Markdown: a code block of the tool's name and
its description under it, a code block of its arguments, and the card's text after them, with the `Approve` and
`Reject` buttons under the message. The fence of each code block SHALL be longer than any run of backticks in it, so
that nothing of the call is parsed. Arguments that fit SHALL be shown whole. The channel SHALL return that message's
identifier.

#### Scenario: Pipeline: A card whose arguments fit shows them whole
- **GIVEN** a Telegram channel talking to a transport of the test, and a card for approval `7-1` of `delete_note`
  with the description `Deletes a note permanently` and the arguments `{"path":"old.md"}`
- **WHEN** `SendApproval` is called with that card
- **THEN** it posts one `sendRichMessage` of two code blocks, one of `delete_note` and `Deletes a note permanently`
  under it and one of `{"path":"old.md"}`, with `Approve` (`ap:7-1:1`) and `Reject` (`ap:7-1:0`), and returns the
  identifier of that message

#### Scenario: Pipeline: The text of a card stands between the call and the buttons
- **GIVEN** a card of `delete_note` with the text `It is **old**.` and `Delete it?` on the next line
- **WHEN** `SendApproval` is called with that card
- **THEN** it posts one `sendRichMessage` whose Markdown ends with that text, after the code block of the arguments

#### Scenario: Pipeline: Backticks in a call do not end its code block
- **GIVEN** a card whose description holds a line of three backticks and whose arguments hold four
- **WHEN** `SendApproval` is called with that card
- **THEN** the fences of the two code blocks are of four and of five backticks

#### Scenario: The owner reads a card of one message
- **GIVEN** the production installation after the deployment of this change
- **WHEN** the owner asks Duq for an action whose tool has consequences
- **THEN** the owner receives one message with the tool's name, its description, the arguments of the call, what Duq
  says of it and the buttons `Approve` and `Reject`, and pressing `Approve` runs the action once

### Requirement: Arguments that do not fit a card are cut with a mark
Arguments that do not fit a card SHALL be shown from their beginning up to what the message holds within 32768
UTF-16 code units, never cut inside a surrogate pair, with the paragraph `Arguments cut to fit one message; characters
not shown: <n>` after them. A card's text longer than half of that SHALL be cut so too, with `Text cut to fit one
message; characters not shown: <n>`. The name and the description SHALL NOT be cut. The approved call runs with the
whole frozen arguments.

#### Scenario: Pipeline: A card whose arguments do not fit is one message that says how much is not shown
- **GIVEN** a Telegram channel talking to a transport of the test, and a card for approval `7-1` of `write_note`
  with the description `Writes a note` whose arguments are 40 lines of 1000 letters `a`, 40040 characters
- **WHEN** `SendApproval` is called with that card
- **THEN** it posts one `sendRichMessage` with the first 32660 characters of the arguments and then the paragraph
  `Arguments cut to fit one message; characters not shown: 7380`; the message has `Approve` and `Reject`, and its
  identifier is returned

#### Scenario: Pipeline: A text longer than half a card is cut with a mark
- **GIVEN** a card whose text is an unclosed code block of 32768 letters `a`
- **WHEN** `SendApproval` is called with that card
- **THEN** it posts one `sendRichMessage` that shows the call whole and the beginning of the text, whose code block is
  closed before the paragraph `Text cut to fit one message; characters not shown: <n>`

#### Scenario: Pipeline: A cut of a card's arguments never falls inside a surrogate pair
- **GIVEN** a card of `write_note` with the description `Writes a note` whose arguments are 20000 characters `🗑`,
  two UTF-16 code units each
- **WHEN** `SendApproval` is called with that card
- **THEN** it posts one `sendRichMessage` with the first 16330 characters of the arguments and then the paragraph
  `Arguments cut to fit one message; characters not shown: 3670`

#### Scenario: Pipeline: A card whose description leaves no room shows no arguments
- **GIVEN** a card whose description is 32768 letters `a` and whose arguments are `{"path":"old.md"}`
- **WHEN** `SendApproval` is called with that card
- **THEN** it posts one `sendRichMessage` whose description is whole, whose code block of the arguments is empty and
  whose last paragraph is `Arguments cut to fit one message; characters not shown: 17`

### Requirement: A model call names a session only of the engine the core runs
The `data` of `model.replied` SHALL hold, as `engine`, the name of the engine that produced the reply: the value of
`DUQ_ENGINE`, which `cmd/duq` gives the agent as `Parts.EngineName` and the agent refuses when empty. A model call
SHALL name the session of the latest `model.replied` only when that `model.replied` holds the name of the engine the
core runs; when it holds another name, or none, the call SHALL name no engine session and carry the context of the
journal.

#### Scenario: Pipeline: A session another engine issued is not named
- **GIVEN** a journal that holds an answered turn of `first` whose `model.replied` holds the session `s1` and the
  engine `other`, and a core that runs the engine `example`
- **WHEN** the owner sends `second`
- **THEN** the engine is called once, with an empty session and the messages `first`, its answer and `second`, and
  the `model.replied` of that turn holds the engine `example`

#### Scenario: Pipeline: A session recorded without its engine is not named
- **GIVEN** a journal that holds an answered turn whose `model.replied` holds the session `kept` and no `engine`
- **WHEN** the owner sends a message
- **THEN** the engine is called once, with an empty session

#### Scenario: Pipeline: An agent without the name of its engine is refused
- **WHEN** an agent is built of parts whose `EngineName` is empty
- **THEN** it fails with `agent: no EngineName`

#### Scenario: The first answer after a switch of the engine starts a session of the new engine
- **GIVEN** the owner has sent `My word is tea.` and got the answer on one subscription runtime
- **WHEN** the owner switches the engine to the other subscription runtime with `/engine` and then sends `What is my
  word?`
- **THEN** the answer contains `tea`, the log of the service `engine` holds no line of a session that was not found,
  and the `data` of that turn's `model.replied` holds the name of the new engine and a session other than the one of
  the turn before

### Requirement: A turn waits for the engine's service
A stopped or unreachable engine service SHALL NOT fail a turn. When the service does not serve for
`DUQ_ENGINE_DOWN_AFTER` seconds, the core SHALL send `Parts.EngineDown` to the owner once per turn and append
`engine.awaited` (`{}` or `{"error":"<text>"}`), and keep waiting until it serves. The owner SHALL receive the answer
once and no `Turn failed`.

#### Scenario: A deployment during a turn does not fail it
- **GIVEN** the production installation with an engine that has a runtime, and the owner's message the engine is
  working on
- **WHEN** `docker compose restart engine` is run
- **THEN** the owner receives the answer to that message, once, no `EngineDown` notice, and no `Turn failed`
- **AND** the journal holds one `turn.started` and one `turn.finished` without an error for that turn

#### Scenario: A message sent while the runtime's service is stopped is answered when it starts
- **GIVEN** the production installation with an engine that has a runtime
- **WHEN** `docker compose stop engine` is run, the owner sends `hello`, 30 seconds pass, and `docker compose start engine` is run
- **THEN** after 30 seconds the owner receives the `EngineDown` notice, and after `start engine` the answer to `hello` once

#### Scenario: Pipeline: A step cut by the stop of the engine's service is taken again
- **GIVEN** an agent whose engine answers `first` in the session `kept` and ends the first step of `second` with
  `engine.ErrUnreachable`
- **WHEN** the owner sends `first` and then `second`
- **THEN** the engine is called three times, the third time with an empty session and the messages of both turns
- **AND** the owner is sent the two answers and nothing else, and the journal holds one `turn.started` for each
  message and no `turn.finished` with an error

#### Scenario: Pipeline: A step waits until the engine's service serves
- **GIVEN** the client of the engine over gRPC whose first connection is refused, and a served engine behind the
  next one
- **WHEN** a step is made
- **THEN** it returns the reply of the served engine

#### Scenario: Pipeline: The stop of the engine's service during a step cuts the step
- **GIVEN** the client of the engine over gRPC, and a served engine working on its step
- **WHEN** the server is stopped
- **THEN** the step fails with `engine.ErrUnreachable`

#### Scenario: Pipeline: A serving service does not call Waiting and runs one health check before the stream
- **GIVEN** a gRPC engine client with a serving health and engine server
- **WHEN** `Step` is called
- **THEN** `Waiting` is not called and one health check precedes the stream

#### Scenario: Pipeline: A service starting within the bound replies without calling Waiting
- **GIVEN** a gRPC engine client with `downAfter` of 30 seconds and a fake clock, and a server that starts after 10 seconds
- **WHEN** `Step` is called
- **THEN** it returns the reply and `Waiting` is not called

#### Scenario: Pipeline: A service starting after the bound calls Waiting once and then replies
- **GIVEN** a gRPC engine client with `downAfter` of 30 seconds and a fake clock, and a server that starts after 1 hour
- **WHEN** `Step` is called
- **THEN** `Waiting` is called once after 30 seconds, and `Step` returns the reply once the server starts

#### Scenario: Pipeline: Context cancellation while waiting returns the context error without calling Waiting
- **GIVEN** a gRPC engine client waiting for an unstarted server
- **WHEN** the step context is cancelled before the bound
- **THEN** `Step` returns the context error and `Waiting` is not called

#### Scenario: Pipeline: Multiple Waiting calls in one turn send EngineDown once
- **GIVEN** an agent with `EngineDown` set and an engine that calls `Waiting` twice in one turn
- **WHEN** the owner sends `one`
- **THEN** the owner is sent `EngineDown` once followed by the answer, and the journal holds one `engine.awaited` `{}`

#### Scenario: Pipeline: A failed EngineDown send records its error and continues the turn
- **GIVEN** an agent whose channel fails the send of `EngineDown` and succeeds afterwards
- **WHEN** the engine calls `Waiting` and then replies
- **THEN** the journal holds `engine.awaited` with `{"error":"..."}` and the turn delivers the answer

#### Scenario: Pipeline: A journal with engine.awaited is read cleanly on start
- **GIVEN** a journal holding an `engine.awaited` event
- **WHEN** an agent starts on that journal
- **THEN** `Start` succeeds

### Requirement: A failed send is stored as send.failed
`send.failed` SHALL be an event of the turn, declared in `internal/agent/events.go`, whose `data` is
`{"error":"<text>"}` for a message that did not arrive and `{"error":"<text>","refused":true}` for one refused for
good. The core SHALL append `answer.undelivered` no more and SHALL read one a journal holds as a `send.failed` of a
message refused for good with its error. No table and no column is added.

#### Scenario: Pipeline: A journal that holds answer.undelivered and send.failed is read at the start
- **GIVEN** a journal with a turn that ends with `answer.undelivered` and a later turn that ends with `send.failed`
- **WHEN** the agent starts and runs
- **THEN** the start succeeds, the engine is not called, and the channel is sent nothing

#### Scenario: An answer that arrives at once leaves no send.failed
- **GIVEN** the production installation
- **WHEN** the owner sends `hello` and the answer arrives
- **THEN** the turn's rows of the table `events` are five, none of them `send.failed`, and the core's log holds no
  `answer not delivered` of that turn

### Requirement: An open turn of a channel the core does not run stops the start
`Start` SHALL fail with `turn <origin> names the channel "<name>", which the core does not run` when the journal
holds an open turn whose input names a channel that is not among the channels of the core. The core SHALL call no
model and send nothing for any turn before it. The check SHALL be made once, at the start: an input received
later names a channel of this core.

#### Scenario: Pipeline: An open turn of a channel the core does not run stops the start
- **GIVEN** a journal that holds an `input.received` of the kind `message` with the origin `gone:one` and the
  channel `gone`, and nothing after it
- **WHEN** an agent whose one channel is `example` is started on it
- **THEN** `Start` returns `turn gone:one names the channel "gone", which the core does not run`, and the engine
  is not called

### Requirement: Telegram supports inbound voice messages and modality-aware replies

`telegram.Receive` SHALL download private `m.Voice` audio bounded by `DUQ_VOICE_MAX_BYTES` and pass it to `intake` for `speech.Transcribe`. The model SHALL see `[channel: telegram, modality: voice, reply_modes: text,voice]`, and `telegram.SendVoice` SHALL deliver voice replies when voice modality is selected.

#### Scenario: Pipeline: Inbound Telegram voice message is transcribed and answered by voice
- **GIVEN** an owner voice message in Telegram and `speechtest.Memory` returning `"сколько времени"`
- **WHEN** the turn completes with default reply modality
- **THEN** `speech.Transcribe` is called once, the model sees `[channel: telegram, modality: voice, reply_modes: text,voice]`, and `telegram.SendVoice` is called with synthesized OGG bytes

### Requirement: A failure nobody waits for starts a turn
When no turn is open in the runner and the journal holds a failure (`send.failed`, `answer.undelivered`, `approval.decided`
with `unshown`, or `fault.noted`) after which no model call was started, the runner SHALL append one `input.received` of
the kind `notice` with origin `failure:<seq>`, where `<seq>` is the seq of the latest turn with an untold failure, and
run it. If a turn with an unshown card and a failed answer both occurred in one turn, one failure turn SHALL cover
both.

#### Scenario: Pipeline: Multiple failures in one turn start one failure turn
- **GIVEN** an agent whose model requests an approval and returns text, and a channel that fails both `SendApproval`
  and `Send` once
- **WHEN** the owner sends `one`
- **THEN** one failure turn of origin `failure:` starts and carries both `[unshown approval for ...]` and `[send failed: ...]`

#### Scenario: Pipeline: An ordinary message leaves no fault.noted and no failure origin
- **GIVEN** the production installation
- **WHEN** the owner sends an ordinary text message and `/engine`
- **THEN** the journal holds no `fault.noted` and no origin starting with `failure:`, and `/engine` answers

### Requirement: A failure of the answer to a failure waits for the platform
When the failure turn itself fails to deliver (or fails in the engine), no further failure turn SHALL start until the
default channel signals recovery through `channel.Recovery` (or the core restarts on a working platform, or the owner
sends a new message).

#### Scenario: Pipeline: A platform that stays down calls the engine at most twice
- **GIVEN** an agent whose channel fails every send, and a fake clock
- **WHEN** the owner sends `one` and 24 hours pass without a recovery signal
- **THEN** the engine is called twice (for `one` and for its failure) and no more

#### Scenario: Pipeline: A recovery signal after a failed failure turn starts one more turn
- **GIVEN** an agent in the state where the failure turn could not be delivered
- **WHEN** the default channel signals recovery once, and sends now succeed
- **THEN** the engine is called once more and its answer is sent

#### Scenario: Pipeline: Restarting on a working platform after a failed failure turn sends once
- **GIVEN** a journal where the failure turn ended with `send.failed`
- **WHEN** a second agent starts and runs on that journal with a working channel, and then a third starts and runs
- **THEN** the second runs one failure turn and delivers its answer, and the third runs none

#### Scenario: Pipeline: A failure turn whose engine call fails sends Turn failed and stops
- **GIVEN** an agent whose channel fails the send of `one`, and whose engine fails the subsequent failure turn with `X`
- **WHEN** the owner sends `one` and sends now succeed
- **THEN** the owner is sent `Turn failed: X`, and no further failure turn starts

#### Scenario: Pipeline: Answering a failure with silence withholds the answer
- **GIVEN** an agent whose channel fails the send of `one` once, and whose engine answers the failure turn with `NO_REPLY`
- **WHEN** the owner sends `one`
- **THEN** nothing is sent for the failure turn, and its turn ends with `answer.withheld`

#### Scenario: Pipeline: The channel Recovery contract signals once after a failed poll
- **GIVEN** a channel implementing `channel.Recovery`
- **WHEN** one poll fails and the next succeeds, and then two polls succeed in a row
- **THEN** `Recovered()` receives one signal after the recovery and none after the second success

### Requirement: An error of a tool call is its result
When a tool's `Call` returns an error while its context is alive, the application SHALL log `tool call failed` with
`tool` and `error`, and return `tools.Result{Content: err.Error(), IsError: true}` to the model. When the context
ended, the error SHALL be returned as-is.

#### Scenario: Pipeline: A tool call error reaches the model as an error result
- **GIVEN** an agent with a tool whose `Call` returns an error `boom`
- **WHEN** the model calls that tool
- **THEN** the model receives a tool result with `IsError: true` and content `boom`, and finishes the turn

#### Scenario: Pipeline: A tool call cut short by stop returns without finishing the turn
- **GIVEN** an agent with a tool whose `Call` blocks until context cancellation and returns `context.Canceled`
- **WHEN** `Run` stops while the tool is running
- **THEN** `Run` returns nil and the journal holds no `turn.finished` for that turn

### Requirement: Every failure goes where the table of failures says
Failures SHALL route as: tool call -> tool result; answer/card/buttons/command/command-reply/owner-fixed-reply ->
model (`fault`/`failure:`); sign-in end -> `Notify`; model call -> owner `Turn failed:` + next call; engine down ->
owner; stranger reply/draft/spinner/poll-repeat/node-stream/MCP-close -> log (see design); journal/DB/start -> core
exits.

#### Scenario: Pipeline: An untold send.failed in an existing journal wakes the model on start
- **GIVEN** a journal ending with `send.failed`
- **WHEN** the first agent starts and runs, and then a second agent starts and runs
- **THEN** the first agent makes one failure turn, and the second makes none

### Requirement: The core itself never sends a failed send again
After a `send.failed` the core SHALL send neither the message that failed nor the messages after it: not when an
input arrives, not after a start. A finished turn without `send.failed`, whose send was never tried or was cut short by
the core's stop, SHALL be sent after the start as before: that is its first send.

#### Scenario: Pipeline: The core itself sends nothing again after a failed send
- **GIVEN** an agent whose channel fails the send of the answer to `one` once with an error that is not
  `channel.ErrRefused`, and sends after it succeed
- **WHEN** the owner sends `one`
- **THEN** the channel was asked to send the answer to `one` once, the engine was called a second time with the failure
  notice, and its new answer was sent to the owner

#### Scenario: Pipeline: A Turn failed text that cannot be sent closes its turn
- **GIVEN** an agent whose engine fails the step of `one` with `X`, and whose channel fails the send of `Turn failed: X`
  with `E` and succeeds afterwards
- **WHEN** the owner sends `one`
- **THEN** the channel was sent `Turn failed: X` once, the journal of `one` ends with `turn.finished` holding
  `{"error":"X"}` and `send.failed` holding `{"error":"E"}`, and the engine is called again for the failure
