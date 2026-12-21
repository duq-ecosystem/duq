## MODIFIED Requirements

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

## REMOVED Requirements

### Requirement: Core reads three Telegram variables and its engine configuration
**Reason**: it counts three Telegram variables where the adapter reads seven, and does not name the default channel.
**Migration**: the requirement `The core names the variable it cannot start with` keeps its five scenarios.

### Requirement: A core restart runs the interrupted turn again
**Reason**: its pipeline scenario asserts private fields of the application instead of what the engine is given.
**Migration**: the requirement `An interrupted turn is run again after a restart` keeps the behaviour and the
production scenario.

## ADDED Requirements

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
read a field of the fold's state or of the ledger: the parts ask the ledger for the open turn and the open approvals
by its methods, and read those values, which the fold keeps up to date as the journal grows; each part logs by the
logger `Start` gives it.

#### Scenario: Pipeline: A repeated origin is kept once by the ledger
- **GIVEN** an agent whose journal holds the `input.received` with the origin `telegram:7`
- **WHEN** the channel hands over the owner's message `7` again
- **THEN** handing it over succeeds, the journal holds one `input.received` of that origin, and no turn starts

### Requirement: The application is built by agent.New
`agent.New(p Parts) (*Agent, error)` SHALL return the application of its parts and reach nothing outside them. It
SHALL fail with `agent: no <field>` for an absent `Log`, `Engine`, `Gate`, `Tools`, `Journal`, `Identity` or
`Version.Notes`, with `agent: the default channel "<name>" is not one of its channels`, with
`agent: two commands named "<name>"`, and with `the default channel <name> does not support approvals`.

#### Scenario: Pipeline: The agent is not built without a required part
- **GIVEN** the parts of an agent, each of `Log`, `Engine`, `Gate`, `Tools`, `Journal`, `Identity`, `Version.Notes`
  absent in turn
- **WHEN** `agent.New` is called
- **THEN** it fails each time with `agent: no ` followed by the name of the absent field

#### Scenario: Pipeline: The parts of the agent are these fields
- **WHEN** `cmd/duq` builds the application
- **THEN** it fills this struct and no other value of `internal/agent`:

```go
type Parts struct {
	Log            *slog.Logger
	Engine         engine.Engine
	Gate           Gate
	Tools          func(tools.Provider) tools.Provider
	Journal        journal.Journal
	Identity       identity.Identity
	Limits         Limits
	Version        Version
	DefaultChannel string
	Commands       []command.Command
	Channels       []channel.Channel
}
```

### Requirement: The application is started, run and told by three methods
`(*Agent).Start(ctx context.Context) error` SHALL find the owner and read the journal; it fails with `no owner is
paired; run the install command on the server` or `the owner has no account in the default channel <name>`.
`(*Agent).Run(ctx context.Context) error` SHALL serve until `ctx` ends and return the first error of its parts.
`(*Agent).Tell(ctx context.Context, text string) error` SHALL send the owner the text in the default channel, past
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
`internal/environment`, and when no channel adapter has that name, with `DUQ_DEFAULT_CHANNEL: no channel named
"<name>" is run by the core`. It has no default in code.

#### Scenario: Pipeline: An unknown default channel stops the core
- **GIVEN** `DUQ_DEFAULT_CHANNEL=nothing`
- **WHEN** the core is started
- **THEN** it exits with code 1 and standard error contains
  `DUQ_DEFAULT_CHANNEL: no channel named "nothing" is run by the core`

### Requirement: The libraries of telegram-text-turn
`internal/agent` SHALL use the standard library, `encoding/json` for the stored forms, `log/slog` for its log
lines, `embed` for its texts, and `golang.org/x/sync/errgroup` for the start of the parts in `Run` and their first
error. Written by hand, on purpose: the fold of the journal, which is the application itself.

#### Scenario: Pipeline: The application imports no library but errgroup
- **WHEN** `golangci-lint run` runs in the pipeline
- **THEN** it passes, and a non-test file of `internal/agent` that imports a module other than this one and
  `golang.org/x/sync` fails it

### Requirement: The budget of telegram-text-turn
Of the 1 000 lines of working code of `internal/agent` (no blanks, no comments), this capability SHALL take at most
540: `agent.go` 150, `ledger.go` 65, `intake.go` 50, `tell.go` 10, `turns.go` 75, and of `events.go` 150 and of
`context.go` 40. Its tests in `internal/agent` SHALL take at most 320 lines. The tests of the package SHALL never
be more than its working code.

#### Scenario: The lines of the turn loop are stated when its code changes
- **WHEN** a pull request changes a non-test file of `internal/agent`
- **THEN** its description states the working lines of the package before and after, and the number after is not
  above 1 000, nor the tests' above the working code's
