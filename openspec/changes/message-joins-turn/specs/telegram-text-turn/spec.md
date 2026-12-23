## MODIFIED Requirements

### Requirement: Turns run one at a time, and no send stops the core
At most one turn SHALL be running at any moment. Inputs SHALL be given to the engine in the order the journal holds
them, a message that arrives during a turn into that turn when it can take it (`message-joins-turn`), and the answers
SHALL be sent in the order of their turns. A finished turn whose answer was not sent when the core
stopped SHALL be sent after the start that follows, from the journal, before the next turn starts. No failure of a
send SHALL stop the core.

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

### Requirement: The events of a turn have these stored forms
An answered turn SHALL leave, in this order, `input.received`, `turn.started`, `model.replied`, `turn.finished`,
`answer.delivered`; a message that joined another turn SHALL leave `input.received` and `turn.joined`. Their `data` SHALL be the JSON of structs declared in `internal/agent/events.go`, which hold no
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
- **AND** the `data` of a `turn.joined` is `{"into":<seq>}`, the `seq` of the `input.received` of the turn that took it
