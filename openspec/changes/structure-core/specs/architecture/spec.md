## REMOVED Requirements

### Requirement: Everything that starts a turn enters through the inbox

**Reason**: It names an inbox; the code has none. The journal is the queue of inputs, and `input-types` states the
queue.

**Migration**: `An origin the journal holds is a repeat` below keeps the rule of one input per origin and the
scenario `Input published twice is recorded once`.

### Requirement: The engine runtime is signed in with one command

**Reason**: It names three variables for every engine. An engine without a runtime reads neither
`DUQ_ENGINE_COMMAND` nor `DUQ_ENGINE_DIR`, and reads the database and the key of the store.

**Migration**: `duq login signs the engine in with the variables its engine uses` below, with the three scenarios.

### Requirement: The new packages keep the import rules

**Reason**: "New" was true of one change. Its scenario asked that the configuration hold a rule for four packages;
every package has a rule now.

**Migration**: `Every package has one strict import rule` below.

### Requirement: Models are named by level in one table

**Reason**: The scenario `Model of the environment is not read` demands a test that passes for any variable nobody
reads, and `Table names a model of every level for every adapter` a test that parses the file a second time.

**Migration**: `The table of models names every level for every adapter` below: the table is checked by the code at
the start.

## MODIFIED Requirements

### Requirement: Production runs the target architecture
The production server SHALL answer the owner by the engine the core calls: the model provider for an engine without
a runtime, and the runtime in the container of the service `engine` for an engine with one, signed in with
`duq login`.

#### Scenario: Pipeline: production answers through the core's engine
- **GIVEN** the deployment job of a commit is green and the engine is signed in
- **WHEN** the owner writes `Reply with the single word: pong` to the bot in Telegram
- **THEN** the owner's chat receives a message whose text contains `pong`
- **AND** the production journal holds that turn's five events, the last one `answer.delivered`
- **AND** after the owner writes `What is your name? Answer in one word.`, the chat receives a message whose text
  contains `Duq`
- **AND** after the core's container is restarted and the owner writes
  `Which single word did I ask you to reply with?`, the chat receives a message whose text contains `pong`

## ADDED Requirements

### Requirement: An origin the journal holds is a repeat
An input SHALL become a turn only as one `input.received` of the journal, which names its origin:
`<channel>:<message id>` for what a channel hands over, `version:<version>` for a version. The core SHALL append one
`input.received` per origin: an input whose origin the journal holds SHALL be confirmed to the channel and change
nothing. No broker and no second store SHALL hold an input.

#### Scenario: Input published twice is recorded once
- **GIVEN** a running core
- **WHEN** the channel hands the core twice the same message of the owner, with an origin O that the journal does not
  hold and the text `hello`
- **THEN** the owner receives exactly one answer
- **AND** the table `events` holds exactly one row with the origin O

### Requirement: duq login signs the engine in with the variables its engine uses
`duq login` SHALL read `DUQ_ENGINE` and `DUQ_ENGINE_TIMEOUT`; for an engine with a runtime also `DUQ_ENGINE_COMMAND`
and `DUQ_ENGINE_DIR`; for one without, `DUQ_ENGINE_URL`, `DUQ_POSTGRES_DSN` and `DUQ_STORE_KEY`. It SHALL run that
engine's sign-in on the caller's terminal and exit with 0 when it is accepted. An absent or wrong variable, or a
failed sign-in, SHALL end it with one line `duq: <error>` and the exit code 1.

#### Scenario: Login signs the runtime in
- **GIVEN** `DUQ_ENGINE_COMMAND` naming the engine's runtime and an empty directory as `DUQ_ENGINE_DIR`
- **WHEN** `duq login` is run and its sign-in is completed
- **THEN** it exits with code 0
- **AND** a core started with the same variables answers the owner

#### Scenario: Login reports a missing runtime
- **GIVEN** `DUQ_ENGINE_COMMAND` naming a file that does not exist
- **WHEN** `duq login` is run
- **THEN** it exits with code 1 and standard error is one line that starts with `duq: ` and contains
  `DUQ_ENGINE_COMMAND`

#### Scenario: Pipeline: A kept sign-in that cannot be read names the engine's directory
- **GIVEN** an engine with a runtime whose `DUQ_ENGINE_DIR` holds a directory where the file of its sign-in is
- **WHEN** `duq login --status` is run
- **THEN** it exits with code 2 and standard error is one line that starts with `duq: DUQ_ENGINE_DIR: `

#### Scenario: Extra argument after login
- **WHEN** `duq login extra` is run
- **THEN** the exit code is 1 and standard error is `duq: unexpected argument: extra`

### Requirement: The table of models names every level for every adapter
`internal/models/models.json` SHALL be the only place that names a model: for each of the levels `default`, `cheap`
and `strong`, the model of every registered engine adapter and of no other. The process that runs the engine, the
core for an engine without a runtime and `duq engine` for one with, SHALL check the table against the registered
adapters at its start and make every call on the model of the level `default`; none SHALL read a model from its
environment.

#### Scenario: Core calls the model of the default level
- **GIVEN** a running core
- **WHEN** the owner sends a message
- **THEN** the engine's call names the model the table names for the level `default` of the core's engine

#### Scenario: Pipeline: A table that lacks a model of an adapter is refused
- **WHEN** a table whose level `cheap` names no model for the adapter `a` is checked against the adapters `a` and `b`
- **THEN** the check fails with `models.json: the level "cheap" names no model for the engine adapter "a"`

#### Scenario: Pipeline: A table that names an adapter nobody registered is refused
- **WHEN** a table that names a model of the adapter `c` at every level is checked against the adapters `a` and `b`
- **THEN** the check fails, and its error names the level and `c`

### Requirement: The core has ports, an application, adapters and composition roots
A port package SHALL hold interfaces, their values and the constructors of those values; it SHALL import no adapter
and none of `net`, `net/http`, `os`, `os/exec`, `database/sql` and `syscall`. The application SHALL import ports
only. An adapter SHALL lie below its port and be imported only by a registry or a composition root. `cmd/duq` and
`cmd/duq-node` SHALL hold wiring and no use case, and nothing SHALL import them.

#### Scenario: Pipeline: A port that reaches the network fails the linter
- **WHEN** the linter checks a file of a port package that imports `net/http`
- **THEN** it fails

### Requirement: Every package has one strict import rule
The linter configuration SHALL hold one strict rule for every package under `internal/` and `cmd/`, allowing exactly
what the package imports, and a last rule that refuses every import of this module to a package no rule names.
`docs/architecture.md` SHALL state the layers and SHALL name the linter configuration as the one list of imports.

#### Scenario: Pipeline: A package without a rule fails the linter
- **WHEN** the linter checks a new package under `internal/` that imports a package of this module and that no rule
  names
- **THEN** it fails

### Requirement: architecture is built of these packages
The capability SHALL be built of `internal/dialog` (the values of a conversation), `internal/journal` (the port of
the journal), `internal/journal/postgres` (the journal in Postgres), `internal/tools` (the port of the tools) and
`internal/models` (the table of models), with the doubles `internal/journal/journaltest` and
`internal/tools/toolstest`. All but the adapter of Postgres SHALL import the standard library only.

#### Scenario: Pipeline: The linter holds the imports of the packages of architecture
- **WHEN** the linter runs on the repository
- **THEN** the rules of `internal/dialog`, `internal/journal`, `internal/tools` and `internal/models` allow the
  standard library alone, and the linter reports nothing

### Requirement: The adapter of the journal is imported by the composition root alone
`internal/journal/postgres` SHALL import the standard library, `internal/journal` and `github.com/jackc/pgx/v5`, and
SHALL be imported only by `cmd/duq` and `test/integration`. `internal/models` SHALL be imported only by `cmd/duq`.
The packages `journaltest` and `toolstest` SHALL be imported by test files only.

#### Scenario: Pipeline: The application cannot import the journal of Postgres
- **WHEN** the linter checks a file of `internal/agent` that imports `internal/journal/postgres`
- **THEN** it fails

### Requirement: The values of a conversation
`internal/dialog` SHALL declare `Role` (`user`, `assistant`), `PartType` (`text`, `reasoning`, `tool_call`,
`tool_call_response`), `Part`, `Message` with `Text() string` and `HasToolParts() bool`,
`TextMessage(role Role, text string) Message`, and `Usage` with `InputTokens`, `OutputTokens` and
`CacheReadInputTokens`, each an `int64`. Their JSON SHALL be the stored form of a message and SHALL keep its keys.

#### Scenario: Pipeline: A message with a tool part says so
- **WHEN** `HasToolParts` is asked of a message of one text part, and of a message that holds a `tool_call` part
- **THEN** it answers false for the first and true for the second

### Requirement: The port journal
`journal.Journal` SHALL have `Append(ctx context.Context, events ...Event) error`, which adds the events in order,
all or none, and returns `journal.ErrDuplicate` when the journal holds an event's `Origin`; and
`Read(ctx context.Context, after int64) ([]Event, error)`, which returns the events with `Seq` above `after`, in
order. An `Event` SHALL hold `Seq int64`, `Time time.Time`, `Turn int64`, `Type string`, `Origin string` and
`Data json.RawMessage`; the journal assigns `Seq` and `Time`.

#### Scenario: Pipeline: An append with a held origin adds none of its events
- **GIVEN** a journal that holds an `input.received` with the origin `o`
- **WHEN** one append carries an event without an origin and an `input.received` with the origin `o`
- **THEN** it returns `journal.ErrDuplicate`, and the journal holds what it held

### Requirement: The port tools
`tools.Provider` SHALL have `List(ctx context.Context) ([]Tool, error)` and
`Call(ctx context.Context, name string, arguments json.RawMessage) (Result, error)`. A call of a name the provider
does not offer SHALL return `tools.UnknownTool(name)` and no error; an error SHALL mean a failure of the core, not
of the tool. `Tool.Schema()` SHALL give `tools.EmptySchema` for a tool that names no schema, and
`tools.Arguments(raw string)` an empty object for a blank text.

#### Scenario: Pipeline: Every provider answers an unknown name with one result
- **WHEN** the contract suite of the tools port calls a name the provider does not offer
- **THEN** the result is `tools.UnknownTool` of that name, an error result, and the call returns no error

### Requirement: The value of a tool
`tools.Tool` SHALL hold `Name`, `Description`, `InputSchema json.RawMessage`, `Consequences bool`, `Deferred bool`,
`Group string` and `Card func(ctx context.Context, arguments json.RawMessage) (card string, frozen json.RawMessage,
refused string, err error)`, nil for a tool without a card: the text the owner approves, the arguments the approved
call runs with, and the refusal of a call that is not asked. `tools.Result` SHALL hold `Content string` and
`IsError bool`.

#### Scenario: Pipeline: A refusal of a card is told apart from its text
- **WHEN** the card of a tool with consequences returns a refusal for a call
- **THEN** the gate answers the model with the refusal as an error result, and asks the owner nothing

### Requirement: The table of models is read by one package
`internal/models` SHALL declare `Level` with `Default`, `Cheap` and `Strong`; `Table`, a
`map[Level]map[string]string`; `Load() (Table, error)`, which reads the embedded `models.json`; and
`Table.Check(adapters []string) error`, which fails unless every level names a model for exactly those adapters.
`cmd/duq` SHALL call `Check` with the names of the registry of engine adapters.

#### Scenario: Pipeline: The shipped table passes the check of the registered adapters
- **WHEN** the core's function is called with a complete environment and a database that answers
- **THEN** it does not end with an error of `models.json`

### Requirement: The adapter of the journal orders the appends
`internal/journal/postgres` SHALL append in one transaction that first takes the advisory transaction lock `1`, so
that the order of `seq` is the order of commits and a reader of the events after N misses none. It SHALL answer the
SQLSTATE `23505` with `journal.ErrDuplicate`, and SHALL store a `Turn` of zero and an empty `Origin` as null.

#### Scenario: Pipeline: Events appended in one call read back in rising order
- **WHEN** three events are appended in one call to the journal of Postgres and all events are read
- **THEN** they are returned in the order given, with rising `Seq`, and a `Turn` of zero is read back as zero

### Requirement: What architecture stores
The journal SHALL be the table `events`, the one store of the conversation: rows are appended, never changed, never
deleted, and every other view of the conversation is derived from it. `seq` orders the events; `turn` names the
`input.received` of a turn and is null on it; `origin` is set on an `input.received` only and is unique; `data` holds
the event's JSON. The capability SHALL keep no secret.

#### Scenario: Pipeline: The migrations create the table events
- **WHEN** the migrations are applied to an empty database
- **THEN** the database holds the table this statement of `internal/migrations/0001_schema.sql` declares:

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

### Requirement: The libraries and the configuration of architecture
`internal/journal/postgres` SHALL make every statement through `github.com/jackc/pgx/v5` (`pgxpool`,
`pgx.BeginFunc`, `pgx.CollectRows`, `pgconn.PgError`). The values of `internal/dialog` follow the message structure
of the OpenTelemetry semantic conventions for generative AI and are written by hand: they are the stored form, and
no library declares it. The packages of the capability SHALL read no variable of the environment.

#### Scenario: Pipeline: pgx is refused outside the packages that keep state
- **WHEN** the linter checks a file of `internal/agent` that imports `github.com/jackc/pgx/v5`
- **THEN** it fails

### Requirement: The budget of architecture
Working code, blank lines and comment lines left out, SHALL be at most: `internal/dialog` 50 lines,
`internal/journal` 20, `internal/journal/postgres` 48, `internal/tools` 42, `internal/models` 38. Tests SHALL be at
most: `internal/dialog` 47, `internal/tools` 17, `internal/models` 50. The doubles and contract suites
`internal/journal/journaltest` and `internal/tools/toolstest` are counted in `test-pyramid`.

#### Scenario: The packages of architecture are within their budget
- **GIVEN** the commit the production installation runs
- **WHEN** the lines of each of these packages are counted, blank lines and comment lines left out
- **THEN** none is above its number
