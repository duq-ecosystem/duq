## MODIFIED Requirements

### Requirement: Every input reaches the model, which may answer with the marker
Every input of the owner SHALL reach the model, a command of the messenger included, marked as `start-signal` states; only the core's own commands do not. `Compiled.Agent` of `internal/persona` SHALL be given whole in every `Default` call with `NO_REPLY` written into `Compiled.Agent` and `Compiled.Talker` from one constant, telling the model that replying `NO_REPLY` sends no message.

#### Scenario: A bare command reaches the model
- **GIVEN** a running core
- **WHEN** the owner sends `/stop`
- **THEN** the journal holds an `input.received` whose message text is `/stop`, followed by the `turn.started` and the
  `model.replied` of its turn

### Requirement: chosen-silence is built of these packages
The capability SHALL be built in `internal/agent` and `internal/persona`: `silence.go` holds the marker constant and `visible`; `internal/persona` writes `Marks.Silence` into the compiled system contours; `turns.go` closes a silent turn with `answer.withheld`; and `live.go` asks `visible` for drafts. No other package SHALL declare the marker constant.

#### Scenario: Pipeline: A silent turn of a press is closed as a silent answer is
- **GIVEN** an agent whose owner presses `Approve` on an approval that is not open
- **WHEN** the turn of the press is delivered
- **THEN** the channel is sent nothing and the turn ends with `answer.withheld`, by the same rule as an answer
  `NO_REPLY`
