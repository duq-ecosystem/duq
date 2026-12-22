## ADDED Requirements

### Requirement: The tests of the Claude adapter replay recordings of the CLI
The files `internal/engine/claude/testdata/<case>.jsonl` SHALL hold what the Claude Code CLI wrote to its output when
run as the adapter runs it: a first line naming its version, then its lines, with no account and no token. A test
whose stream a recording holds SHALL replay the recording and no line written by hand; a line written by hand for
another stream SHALL follow the vendor's documentation, which the test names.

#### Scenario: Pipeline: A recorded session the Claude CLI does not have is replaced by a new one
- **GIVEN** the recording `lost`, in which the CLI, started with `--resume` and a session it does not have, writes
  one result line with `"startup_failure_reason":"resume_target_not_found"` and the error `No conversation found with
  session ID: …`
- **WHEN** a step runs in a session
- **THEN** the adapter starts the CLI again with `--session-id`, and the step is answered in the new session

#### Scenario: Pipeline: The recorded stream of a Claude CLI that has no credential it accepts signs the engine out
- **GIVEN** the recording `no-credential`, in which the CLI writes an assistant line with
  `"error":"authentication_failed"` and a result line with `"is_error":true` and the text `Not logged in · Please run
  /login`
- **WHEN** a step runs with a kept token
- **THEN** the step fails with the signed-out error, and the token is removed

#### Scenario: Pipeline: A model call the Claude CLI repeats by itself is answered
- **GIVEN** a CLI that writes the system line of the subtype `api_retry` with `"error":"rate_limit"`, as the vendor
  documents a repeated call, and then the lines of an answered call
- **WHEN** a step runs
- **THEN** the step is answered with the text and the usage of the call

#### Scenario: Pipeline: A line of the Claude CLI that is not JSON fails the step with the line
- **GIVEN** a CLI that writes the line `Killed` in the middle of its stream
- **WHEN** a step runs
- **THEN** the step fails with an error that begins with `the Claude CLI wrote "Killed\n": `
