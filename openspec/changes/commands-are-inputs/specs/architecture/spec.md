## ADDED Requirements

### Requirement: A command of the core is a turn of the journal

A command of the core SHALL be an `input.received` of the kind `command`, which opens a turn as every input does:
the fold SHALL hold one list of open turns and no list of commands, and the first open turn SHALL be the one the
runner runs. The fold SHALL put no message of a turn of a command into the context of the model. The fold SHALL
read `command.received` and `command.ended` of a journal written before as events that change nothing; the core
SHALL append neither.

#### Scenario: Pipeline: A command stands among the open turns in the journal's order
- **WHEN** an `input.received` of the owner's `hello`, and an `input.received` of the kind `command` with the origin
  `example:7`, the command `probe` and the words `one` and `two`, given as literal text in the test, are folded
- **THEN** the open turns are the turn of `hello` and then the turn of the command, with its name and its words,
  and storing the same facts again gives the same JSON

#### Scenario: Pipeline: The events of a command written before change nothing
- **WHEN** an `input.received` of the owner's `hello`, a `command.received` with the origin `example:7` and the
  data `{"channel":"example","address":"4242","command":"probe"}`, a `command.received` with the origin
  `example:8`, and a `command.ended` with the data `{"id":"example:7"}`, given as literal text in the test, are
  folded
- **THEN** the fold returns no error, the one open turn is the turn of `hello`, and the context of the model is as
  it is without the three events

#### Scenario: Pipeline: A core on a journal with a command written before runs nothing of it
- **GIVEN** a journal that holds a `command.received` of the command `probe` with the origin `example:7` and no
  `command.ended`
- **WHEN** an agent with the recording command `probe` starts and runs on it
- **THEN** `probe` is not called, nothing is sent of it, and the journal gains no event of it

## MODIFIED Requirements

### Requirement: What architecture stores
The journal SHALL be the table `events`, the one store of the conversation: rows are appended, never changed, never
deleted. `seq` orders the events; `turn` names the `input.received` of a turn and is null on it; `origin` is set on
an `input.received` only and is unique; `data` holds the event's JSON. A journal written before MAY hold
`command.received`, with an origin, and `command.ended`, both with a null `turn`. The capability SHALL keep no
secret.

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
enter the journal as an input of the kind `message`. A press of anybody but the owner, or on a choice of no command,
SHALL be ignored.

#### Scenario: Pipeline: The agent runs a command it was given

- **WHEN** the agent is built with a command named `probe` and the owner sends `/probe one two`
- **THEN** the command runs once with the words `one` and `two`, its reply is sent to the owner, and the journal
  gains one `input.received` of the kind `command` and the events of its turn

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
- **THEN** Duq answers with the list of the connected servers, and the journal keeps of the message one input of
  the kind `command` with its turn

## REMOVED Requirements

### Requirement: The events of a command belong to no turn

**Reason**: They were a second family of events with a list and an order of their own beside the turns. A command
is an input, and its events are the events of its turn.
**Migration**: `A command of the core is a turn of the journal`.
