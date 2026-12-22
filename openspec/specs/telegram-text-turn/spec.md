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
The core SHALL append each accepted message to the journal, with the origin `telegram:<update id>`, and SHALL confirm
the update to Telegram, by asking for the next offset, only after the journal has stored it. An update that Telegram
delivers again SHALL NOT create a second turn.

#### Scenario: Redelivered update is answered once
- **GIVEN** a running core
- **WHEN** Telegram delivers the same update, a text `hello` of the owner, in two `getUpdates` answers
- **THEN** the owner receives exactly one answer, and the journal holds one `input.received` with the origin of that
  update

#### Scenario: Update received before a stop is answered after the start
- **GIVEN** a running core whose engine is working on a turn of the owner's text `first`, and the owner's later text
  `hello` already in the journal
- **WHEN** the core is stopped and started again
- **THEN** the owner receives the answer to `first` and then the answer to `hello`, each once, and no
  `Turn failed` message

### Requirement: Polling continues after a Telegram error
When `getUpdates` fails with a network error or a status other than 401, the core SHALL stay up and call it again
with the same offset, with a growing pause between attempts made by the retry library named in the design.

#### Scenario: Polling continues after a server error
- **GIVEN** a running core whose `getUpdates` call has failed with a network error or a server error of Telegram
- **WHEN** the owner sends `hello`
- **THEN** the owner receives the answer to `hello`

### Requirement: Turns of a chat run one at a time, in order
At most one turn SHALL be running at any moment. Inputs SHALL be given to the engine in the order the journal holds
them, and their answers SHALL be sent in the same order. An answer that could not be sent SHALL end the core with
`duq: <error>` and exit code 1, and the journal SHALL hold no `answer.delivered` of its turn; after the start that
follows, the core SHALL send that answer, from the journal, before the next turn starts.

#### Scenario: Second message waits for the first
- **GIVEN** a running core
- **WHEN** the owner sends a message whose answer takes the model a while, and then `second` before that answer
  arrives
- **THEN** the `turn.started` of `second` follows the `turn.finished` of the first message in the journal
- **AND** the owner receives the answer to the first message and then the answer to `second`, in that order

#### Scenario: Undelivered answer stops the core
- **GIVEN** a journal with a finished turn of the owner's `one` without `answer.delivered`, and a channel whose sends
  fail
- **WHEN** the core delivers the answers of the journal
- **THEN** it stops with the error of the send, and the journal still holds no `answer.delivered` of that turn

#### Scenario: Unsent answer is sent before the next turn
- **GIVEN** a running core whose send of the answer to the owner's `one` has failed
- **WHEN** the core's container has restarted and the owner sends `two`
- **THEN** the log of the stopped core ends with `duq: deliver the answer of telegram:<update id>: <error>`
- **AND** the owner receives the answer to `one` and then the answer to `two`, in that order, and the journal holds
  one `answer.delivered` of each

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
pass through the approval gate. A turn ending without text after a built-in tool rejection SHALL fail with
`the model tried to use a tool Duq did not offer.`

#### Scenario: Tool permission is rejected
- **WHEN** the runtime asks permission to use a built-in tool during the turn of the owner's message, the turn ends
  without text, and then the owner sends `second`
- **THEN** the owner receives `Turn failed: the model tried to use a tool Duq did not offer.` and then the
  answer to `second`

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
The context of every later model call SHALL hold, after the owner's message of a failed turn, the text the owner
was sent for it, `Turn failed: <error>`, as a message of the assistant, so that the model sees that the turn failed and what the owner was told. The model call after a failed turn SHALL NOT continue the engine session
of the calls before it: it starts a session from the context.

#### Scenario: Message after a failed turn is answered
- **GIVEN** a turn of the owner's message `write a long story` that failed with the engine's time limit
- **WHEN** the owner sends `Reply with the one word: ok`
- **THEN** the owner is sent `ok`

#### Scenario: Session of a failed turn is not continued
- **GIVEN** an engine with sessions, and a turn of the owner's message that failed with the engine's time limit
- **WHEN** the owner sends the next message
- **THEN** the `model.replied` of that turn names another session than the `model.replied` before the failed turn

### Requirement: No error holds the bot token
The text of an error of a call to Telegram, in the log, on standard error and in the journal, SHALL hold `<token>`
in place of the bot's token.

#### Scenario: Error of an unreachable Telegram does not hold the token
- **GIVEN** a configuration whose `DUQ_TELEGRAM_API_URL` names an address nothing listens on
- **WHEN** the core starts
- **THEN** it exits with code 1, and its standard error names the address with `<token>` and does not hold the token

### Requirement: An engine that cannot be reached is named
When the core cannot reach the engine, the turn SHALL fail with the engine port's error `the engine is not reachable.`,
and the owner SHALL receive `Turn failed: the engine is not reachable.` and no text of the transport.

#### Scenario: A stopped runtime's service is named
- **GIVEN** the production installation with the engine `claude`
- **WHEN** `docker compose stop engine` is run and the owner sends `hello`
- **THEN** the owner receives `Turn failed: the engine is not reachable.`
- **AND** after `docker compose start engine` the owner's next message is answered

#### Scenario: Pipeline: Unavailable is the unreachable engine
- **GIVEN** the client of the engine over gRPC joined to a server that is not serving
- **WHEN** a step is made
- **THEN** it fails with the error `the engine is not reachable.`, which is the engine port's named error

### Requirement: A press acknowledged too late is still taken
A press on an approval button that Telegram no longer lets the bot acknowledge SHALL be handed to the core and its
update SHALL be confirmed, as for any other press. Any other failure of the acknowledgement SHALL fail taking the
update.

#### Scenario: Pipeline: A press acknowledged too late is still taken
- **GIVEN** a Telegram channel whose `answerCallbackQuery` is refused with `400` and the description
  `Bad Request: query is too old and response timeout expired or query ID is invalid`
- **WHEN** `Receive` takes update `55`, a private `callback_query` pressing `Approve` on `7-1`
- **THEN** the press is handed to `accept` once, `Receive` does not fail, and the next poll asks from offset `56`

#### Scenario: Pipeline: Another failure of the acknowledgement leaves the update unconfirmed
- **GIVEN** a Telegram channel whose `answerCallbackQuery` is refused with `500`
- **WHEN** it takes a private `callback_query` pressing `Approve` on `7-1`
- **THEN** taking the update fails with the error of the acknowledgement, so that its offset is not confirmed

### Requirement: A long approval card is sent in parts
An approval card SHALL be sent with `sendRichMessage` as blocks, so that nothing of it is parsed: the tool's name
bold, its description under it, its arguments a pre-formatted block. A card whose arguments are longer than one rich
message SHALL be sent whole as several messages, the arguments cut by the rule a long answer is cut by, each part a
pre-formatted block, with the `Approve` and `Reject` buttons under the last message only. The channel SHALL return
the identifier of that last message.

#### Scenario: Pipeline: A card longer than one message is sent in parts with the buttons under the last
- **GIVEN** a Telegram channel talking to a round-tripper transport, and a card for approval `7-1` whose arguments are
  40 lines of 1000 characters
- **WHEN** `SendApproval` is called with that card
- **THEN** it posts two rich messages, each of at most 32768 UTF-16 code units, whose texts joined are the whole card;
  the first has no buttons, the second has `Approve` (`ap:7-1:1`) and `Reject` (`ap:7-1:0`); and it returns the
  identifier of the second message

### Requirement: A private message is served when it is the owner's
The core SHALL ignore updates other than private messages and private approval `callback_query` presses. Through
`identity`, the owner's texts and approval presses SHALL be served (`callback_query` acknowledged after acceptance); a
stranger's message SHALL get `This is a private assistant. It does not talk to strangers.` unstored, and a stranger's
callback SHALL be ignored unstored.

#### Scenario: Message of a stranger gets the stranger's reply
- **WHEN** a user who is not the owner sends the text `hello` to the bot in a private chat, and then the owner sends
  `second`
- **THEN** the stranger receives `This is a private assistant. It does not talk to strangers.` and nothing else
- **AND** the owner receives exactly one answer, to `second`, and the journal holds no `input.received` of `hello`

#### Scenario: Pipeline: Message of a stranger is not kept
- **GIVEN** a core whose owner is known in `telegram` as `4242`, and a Telegram channel whose sends fail
- **WHEN** the channel hands over the text `hello` of the sender `41`
- **THEN** handing it over fails with the error of sending the stranger's reply, and the journal holds nothing

#### Scenario: Owner message in a group is ignored
- **WHEN** the owner sends the text `hello` in a group chat, and then sends `second` in the private chat
- **THEN** the group receives nothing, and the owner receives exactly one answer, to `second`

#### Scenario: Owner photo gets the fixed reply
- **WHEN** the owner sends a photo without text in the private chat
- **THEN** the owner receives `Only text messages are supported.` and the journal holds no turn of it

#### Scenario: Unsent fixed reply leaves the update unconfirmed
- **GIVEN** a channel whose sends fail
- **WHEN** it hands over the owner's message without text
- **THEN** handing it over fails with the error of sending the fixed reply, so that the update is not confirmed

#### Scenario: Pipeline: Telegram channel sends an approval card, receives the button callback and clears the buttons
- **GIVEN** a Telegram channel talking to a round-tripper transport
- **WHEN** `SendApproval` is called for approval `7-1`, `Receive` takes a private `callback_query` pressing `Approve` on
  `7-1`, and `ResolveApproval` marks the message `approved`
- **THEN** `SendApproval` posts a message with inline buttons `Approve` (`ap:7-1:1`) and `Reject` (`ap:7-1:0`),
  `Receive` hands an `Inbound` with `Approval: {ID: "7-1", Approved: true}` to `accept` and calls `answerCallbackQuery`
  only after `accept` returns nil, and `ResolveApproval` edits the message removing the inline keyboard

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
`internal/agent` SHALL import the standard library, `internal/dialog`, `internal/approval` and the port packages
`internal/engine`, `internal/channel`, `internal/command`, `internal/identity`, `internal/journal` and
`internal/tools`, and of the libraries `golang.org/x/sync/errgroup`, and nothing else: no adapter, no `internal/engine/adapter`, no `internal/channel/adapter`, and none
of `net`, `net/http`, `os`, `os/exec`, `database/sql`, `syscall`. Only `cmd/duq` SHALL import it.

#### Scenario: Pipeline: The import rules of the application hold
- **WHEN** `golangci-lint run` runs in the pipeline
- **THEN** it passes, and a non-test file of `internal/agent` that imports any other package of this module, or one
  of the six refused packages of the standard library, fails it

### Requirement: The application is made of parts with one duty each
`internal/agent` SHALL hold one part per duty, one file each: `ledger.go`, the one appender of the journal and its
fold; `intake.go`, the owner check of everything inbound; `turns.go`, the turn loop and the delivery; `events.go`,
every event's stored form and fold; `context.go`, what the model is given; `tell.go`; `agent.go`, which builds,
starts and runs them; and the files the other capabilities of this package state. No part but the ledger SHALL
read a field of `state` or `ledger`.

#### Scenario: Pipeline: A repeated origin is kept once by the ledger
- **GIVEN** an agent whose journal holds the `input.received` with the origin `telegram:7`
- **WHEN** the channel hands over the owner's message `7` again
- **THEN** handing it over succeeds, the journal holds one `input.received` of that origin, and no turn starts

### Requirement: The application is built by agent.New
`agent.New` SHALL return the application of its parts and reach nothing outside them. It
SHALL fail with `agent: no <field>` for an absent `Log`, `Engine`, `Gate`, `Tools`, `Journal`, `Identity` or
`Version.Notes`, with `agent: the default channel "<name>" is not one of its channels`, with
`agent: two commands named "<name>"`, and with `the default channel <name> does not support approvals`.

#### Scenario: Pipeline: The agent is not built without a required part
- **GIVEN** the parts of an agent, each of `Log`, `Engine`, `Gate`, `Tools`, `Journal`, `Identity`, `Version.Notes`
  absent in turn
- **WHEN** `agent.New` is called
- **THEN** it fails each time with `agent: no ` followed by the name of the absent field

### Requirement: The application is started, run and told by three methods
`Start` SHALL find the owner and read the journal; it fails with `no owner is
paired; run the install command on the server` or `the owner has no account in the default channel <name>`.
`Run` SHALL serve until its context ends and return the first error of its parts.
`Tell` SHALL send the owner the text in the default channel, past
the journal; before `Start`, `agent: not started`.

#### Scenario: Pipeline: A core without an owner does not start
- **GIVEN** an identity without an owner
- **WHEN** `Start` is called
- **THEN** it fails with `no owner is paired; run the install command on the server`, and the journal holds nothing

#### Scenario: Pipeline: A text told before the start is refused
- **GIVEN** an agent built by `agent.New` whose `Start` was not called
- **WHEN** `Tell` is called with `hello`
- **THEN** it fails with `agent: not started`, and the channel is sent nothing

### Requirement: Only the runner turns an ended context into a stop
A part of `internal/agent` SHALL return the error of a port as it is. `Run` alone SHALL treat an error returned
after its context ended as the stop of the core and return nil for it. A step or a send cut short by the end of the
context SHALL leave nothing of it in the journal. One method of the turns SHALL write a failed turn:
`turn.finished` with the error's text.

#### Scenario: Pipeline: A stop during a model call leaves the turn open
- **GIVEN** an agent whose engine is working on the turn of the owner's `first`
- **WHEN** the context of `Run` ends and the engine's call returns the context's error
- **THEN** `Run` returns nil, and the journal holds the `turn.started` of that turn and no `turn.finished`

### Requirement: What telegram-text-turn stores
The capability SHALL store the conversation in the table `events` and nowhere else: one row per event, appended,
never changed or deleted; `turn` names the `seq` of the turn's `input.received`, and `origin`, unique, is
`<channel>:<message id>` of an input. The table exists because the journal is the single source of truth of the
conversation (`A-6`). The capability keeps no secret.

#### Scenario: Core creates the table of the journal
- **GIVEN** an empty database
- **WHEN** the core has started
- **THEN** the database holds the table as the migration `0001_schema.sql` declares it:

```sql
CREATE TABLE events (
    seq        bigint      GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    turn       bigint      REFERENCES events (seq),
    type       text        NOT NULL,
    origin     text        UNIQUE,
    data       jsonb       NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);
```

### Requirement: The events of a turn have these stored forms
An answered turn SHALL leave, in this order, `input.received`, `turn.started`, `model.replied`, `turn.finished`,
`answer.delivered`. Their `data` SHALL be the JSON of structs declared in `internal/agent/events.go`, which hold no
type of another package but `dialog.Message` and `dialog.Usage`. An event of a type the fold does not know, or of a
turn that is not open, SHALL stop the start with an error that names its `seq`.

#### Scenario: A turn is stored as five events
- **GIVEN** a running core and the journal's latest row
- **WHEN** the owner sends `hello` and the answer arrives
- **THEN** the table `events` holds five new rows of that turn whose `data` are, by ascending `seq`:

```json
{"kind":"message","channel":"telegram","address":"<chat>","user":"<owner>","message":{"role":"user","parts":[{"type":"text","content":"hello"}]}}
{}
{"message":{"role":"assistant","parts":[{"type":"text","content":"<answer>"}]},"usage":{"input_tokens":1,"output_tokens":1,"cache_read_input_tokens":0},"session":"<session>"}
{}
{}
```

- **AND** the `data` of the `turn.finished` of a failed turn is `{"error":"<cause>"}`

### Requirement: The configuration of telegram-text-turn
`internal/agent` SHALL read no variable: `cmd/duq` reads `DUQ_DEFAULT_CHANNEL`, a string, and gives it as
`Parts.DefaultChannel`. The core SHALL refuse it when it is absent or empty, by the reader of
`internal/environment`, and when no channel adapter has that name, with `DUQ_DEFAULT_CHANNEL: no channel adapter
named "<name>"`. It has no default in code.

#### Scenario: Pipeline: An unknown default channel stops the core
- **GIVEN** `DUQ_DEFAULT_CHANNEL=nothing`
- **WHEN** the core is started
- **THEN** it exits with code 1 and standard error contains
  `DUQ_DEFAULT_CHANNEL: no channel adapter named "nothing"`

### Requirement: The libraries of telegram-text-turn
`internal/agent` SHALL use the standard library, `encoding/json` for the stored forms, `log/slog` for its log
lines, `embed` for its texts, and `golang.org/x/sync/errgroup` for the start of the parts in `Run` and their first
error. Written by hand, on purpose: the fold of the journal, which is the application itself.

#### Scenario: Pipeline: The application imports no library but errgroup
- **WHEN** `golangci-lint run` runs in the pipeline
- **THEN** it passes, and a non-test file of `internal/agent` that imports a module other than this one and
  `golang.org/x/sync` fails it
