## ADDED Requirements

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

## MODIFIED Requirements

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
{"message":{"role":"assistant","parts":[{"type":"text","content":"<answer>"}]},"usage":{"input_tokens":1,"output_tokens":1,"cache_read_input_tokens":0},"session":"<session>","engine":"<engine>"}
{}
{}
```

- **AND** the `data` of the `turn.finished` of a failed turn is `{"error":"<cause>"}`
