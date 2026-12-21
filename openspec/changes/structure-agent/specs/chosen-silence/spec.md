## REMOVED Requirements

### Requirement: Every input reaches the model, which may choose silence
**Reason**: two of its scenarios demand a test that compares the file of the system text with phrases copied from
it, which shows nothing.
**Migration**: the requirement `Every input reaches the model, which may answer with the marker` keeps the
behaviour and the production scenario; what the system text says is read in `internal/agent/system.md`.

## ADDED Requirements

### Requirement: Every input reaches the model, which may answer with the marker
Every input of the owner SHALL reach the model, a command of the messenger included, marked as `start-signal`
states; only the core's own commands do not. The system text of Duq, `internal/agent/system.md`, SHALL be given
whole in every model call with the marker written into it from the one constant, and SHALL tell the model that a
reply of exactly `NO_REPLY` sends its owner no message and that the choice is its own for every input.

#### Scenario: A bare command reaches the model
- **GIVEN** a running core
- **WHEN** the owner sends `/stop`
- **THEN** the journal holds an `input.received` whose message text is `/stop`, followed by the `turn.started` and the
  `model.replied` of its turn

### Requirement: chosen-silence is built of these packages
The capability SHALL be built in `internal/agent` alone: `silence.go`, which holds the marker and its rule;
`system.md`, the system text with the marker's place; and the delivery of `turns.go`, which closes a silent turn
with `answer.withheld` in place of a send. `live.go` asks the same rule what a draft may show. No other package
SHALL name the marker.

#### Scenario: Pipeline: A silent turn of a press is closed as a silent answer is
- **GIVEN** an agent whose owner presses `Approve` on an approval that is not open
- **WHEN** the turn of the press is delivered
- **THEN** the channel is sent nothing and the turn ends with `answer.withheld`, by the same rule as an answer
  `NO_REPLY`

### Requirement: The marker and its rule are in one file
`silence.go` SHALL declare the constant `silence = "NO_REPLY"`, the one place of the marker, and two functions:
`shown(answer string) (text string, sent bool)`, what the owner is sent for an answer and whether anything is, and
`held(answer string) bool`, whether an answer being written may still be the marker alone. The rule is OpenClaw's
`NO_REPLY`; no other code compares a text with the marker.

#### Scenario: Pipeline: The rule of the marker by rows
- **WHEN** `shown` is given ` no_reply ` with a line break, `NO_REPLY` then a line break and `Done.`, `Here it is.`
  then two line breaks and `no_reply`, `I could reply NO_REPLY here.`, and `NO_REPLY.`
- **THEN** it returns nothing sent; `Done.`; `Here it is.`; and the last two unchanged

### Requirement: What chosen-silence stores
The capability SHALL store one row `answer.withheld` of the table `events`, which `telegram-text-turn` states, with
the `data` `{}`, in place of `answer.delivered`, and no table of its own: the row closes the turn, so that a restart
does not run or deliver it again. It keeps no secret.

#### Scenario: Pipeline: A silent turn is closed after a restart
- **GIVEN** a journal with a turn of the owner's `ok` that ends with `answer.withheld`
- **WHEN** the agent starts and runs
- **THEN** the engine is not called and the channel is sent nothing

### Requirement: chosen-silence reads no variable and uses no library
The capability SHALL read no variable: the marker is a constant of the code, not configuration, because the system
text and the rule must name the same word. It SHALL use the standard library only, `regexp`, `strings` and `unicode`; the rule
is written by hand, twenty lines, since no library holds it.

#### Scenario: The marker works on an installation without a variable of it
- **GIVEN** the production installation, whose `.env` holds no variable that names the marker
- **WHEN** the owner sends `Reply with exactly NO_REPLY and nothing else.`
- **THEN** the owner receives no message, and the journal ends that turn with `answer.withheld`

### Requirement: The budget of chosen-silence
Of the 1 000 lines of working code of `internal/agent`, this capability SHALL take at most 20, all of `silence.go`;
`system.md` is text and is not counted. Its tests in `internal/agent` SHALL take at most 30 lines: one table of
`shown` and one of `held`.

#### Scenario: The lines of the marker's rule are stated when its code changes
- **WHEN** a pull request changes `internal/agent/silence.go`
- **THEN** its description states the working lines of the package before and after, the number after not above
  1 000
