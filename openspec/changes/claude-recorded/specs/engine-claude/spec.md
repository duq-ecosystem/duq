## ADDED Requirements

### Requirement: The tests of the Claude adapter replay recordings of the signed-in CLI
The files `answer`, `kept`, `resumed`, `lost` and `terminated` of `internal/engine/claude/testdata/` SHALL hold what
the signed-in Claude Code CLI wrote when run as the adapter runs it: a first line naming its version, then its lines,
with no token and no identifier of an account. The stream of the suite of the engine port SHALL be made of recorded
lines with the script's text and counts; only the lines of a tool use are written by hand.

#### Scenario: Pipeline: A recorded answer of the Claude CLI is the reply
- **GIVEN** the recordings `answer`, of a new session, and `resumed`, of a new process that resumed that session
- **WHEN** a step runs on each
- **THEN** the reply of `answer` is the text `One` with 436 input and 3 output tokens in the recorded session, after a
  start with `--session-id`
- **AND** the reply of `resumed` is the recorded thought and the text `Two` with 448 input and 30 output tokens in
  the same session, after a start with `--resume`

#### Scenario: Pipeline: The recorded CLI answers a second message of its session in the process of the first
- **GIVEN** the recording `kept`, in which one process answered two user lines
- **WHEN** a step runs, and a second step runs in the session of its reply
- **THEN** the replies are `one` with 436 input and 3 output tokens and `two` with 448 input and 18 output tokens,
  and the CLI was started once

#### Scenario: Pipeline: A recorded CLI ended while the model writes fails the step without a result
- **GIVEN** the recording `terminated`, in which the CLI was ended by `SIGTERM` while the model wrote and its output
  ends without a result line
- **WHEN** a step runs
- **THEN** the step fails with `the Claude CLI exited without a result.`
