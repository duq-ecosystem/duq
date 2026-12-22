## ADDED Requirements

### Requirement: The events of a command belong to no turn

The journal SHALL hold two events of a command of the core, both with a null `turn`: `command.received`, with the
origin of its message or press and the data `channel`, `address` and `command`, and `command.ended`, with the data
`id`, that origin. The fold SHALL hold the commands without an end, and the first of the open turns and commands
SHALL be the one with the lowest `seq`. The model SHALL be given nothing of them.

#### Scenario: Pipeline: The events of a command are read as they are stored
- **WHEN** an `input.received` of the owner's `hello`, a `command.received` with the origin `example:7` and the
  data `{"channel":"example","address":"4242","command":"probe"}`, a `command.received` with the origin
  `example:8`, and a `command.ended` with the data `{"id":"example:7"}`, given as literal text in the test, are
  folded
- **THEN** the first open is the turn of `hello`, the state holds one command without an end, `example:8`, the
  context of the model is as it is without the three events, and storing the same facts again gives the same JSON

## MODIFIED Requirements

### Requirement: What architecture stores
The journal SHALL be the table `events`, the one store of the conversation: rows are appended, never changed, never
deleted, and every other view of it is derived from it. `seq` orders the events; `turn` names the `input.received`
of a turn and is null on it and on the events of a command; `origin` is set on an `input.received` and on a
`command.received` only and is unique; `data` holds the event's JSON as the core wrote it. The capability SHALL
keep no secret.

#### Scenario: Pipeline: The migrations create the table events
- **WHEN** the migrations are applied to an empty database
- **THEN** the database holds the table that `internal/migrations/0001_schema.sql` declares and
  `internal/migrations/0003_events_json.sql` changes:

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

### Requirement: A command of the core is a value given to the application

The application SHALL know no command of the core by name. It SHALL take its commands as values of one interface
and run the one whose name the owner's message or press carries. A message of the owner with any other command SHALL
enter the journal as an input. A press of anybody but the owner, or on a choice of no command, SHALL be ignored.

#### Scenario: Pipeline: The agent runs a command it was given

- **WHEN** the agent is built with a command named `probe` and the owner sends `/probe one two`
- **THEN** the command runs once with the words `one` and `two`, its reply is sent to the owner, and the journal
  gains one `command.received` and one `command.ended`, neither with a word of the message

#### Scenario: Pipeline: A press on a choice runs its command

- **WHEN** the owner presses a choice whose identifier is `probe:one`
- **THEN** the command `probe` runs once with the word `one`

#### Scenario: Pipeline: A stranger's press runs nothing

- **WHEN** somebody who is not the owner presses a choice whose identifier is `probe:one`
- **THEN** no command runs and nothing is sent

#### Scenario: The owner switches the engine as before

- **WHEN** the owner sends `/engine` and presses the button of another engine
- **THEN** Duq shows the engine it runs on with a button for every other engine, and after the press tells that it
  switches and answers on the chosen engine

#### Scenario: The owner lists the connectors as before

- **WHEN** the owner sends `/connectors`
- **THEN** Duq answers with the list of the connected servers, and the journal keeps of the message the two events
  of a command and no input

### Requirement: The application is made of parts with one duty each

The application SHALL be made of parts with one duty each: one keeps the journal and its fold, one takes what
arrives from the channels and runs nothing, one leads the approvals, one runs the turns and the commands in the
journal's order, one greets a version. The application SHALL name the approval gate by an interface it declares and
SHALL be given the wrapping of a turn's tools; it SHALL NOT import the discovery of tools.

#### Scenario: Pipeline: The application is not built without the wrapping of a turn's tools

- **WHEN** the application is built from parts without the wrapping of a turn's tools
- **THEN** it is not built, with the error `agent: no Tools`

#### Scenario: Pipeline: The application does not import the discovery of tools

- **WHEN** the linter runs
- **THEN** it refuses an import of `internal/discovery` anywhere but `cmd/duq`

#### Scenario: The owner talks to Duq, approves an action and runs a command as before

- **WHEN** the owner sends a message, asks for a tool of a connected server that asks and approves its card, and
  sends `/connectors`
- **THEN** the message is answered, the answer follows the approval, and the connectors are listed
