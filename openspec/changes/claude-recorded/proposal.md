## Why

The tests of the Claude adapter answered it with a stream nobody had seen. `internal/engine/claude/testdata` held two
recordings, both of a CLI without a sign-in (`outside-recorded`), and every answered call of the tests was written by
hand: the constant `result` of `process_test.go`, and the stream `play` of `contract_test.go` built for the suite of
the engine port. What the signed-in CLI writes for an answer, for a second message, for a resumed session and when it
is ended was supposed, not recorded.

The origin is the one `runtime-recorded` names for the Antigravity adapter: a fact about an outside system that no
file of the repository holds passes every test, whatever the system really does.

## What Changes

Tests and recordings only. No program of Duq changes, and nothing the owner observes.

- The output of the signed-in Claude Code CLI 2.1.356 of the production installation is recorded for five cases and
  kept under `internal/engine/claude/testdata/`, the first line of each file naming the CLI's version: `answer`,
  `kept`, `resumed`, `lost`, `terminated`. `lost` replaces the recording of the same name made without a sign-in.
- The tests whose stream a recording holds replay it: the answered call of the tests of the sign-in and of the lost
  session, and three new tests of the answer, of the second message in one process, and of the CLI ended while the
  model writes. The constant `result` goes.
- The stream of the suite of the engine port (`play`) is made of the lines of the recording `resumed`, with the
  script's text and counts in place of the model's. Its two lines of a tool use stay written by hand and name the
  vendor's page.
- Every replay passes on the adapter as it was: the recordings contradict nothing the adapter reads. `design.md`
  lists what they show and what they do not.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `engine-claude`: the recordings of the signed-in CLI and the tests that replay them.

## Impact

Tests: `internal/engine/claude/contract_test.go`, `process_test.go`, `signin_test.go`, `replay_test.go` (new).
Recordings: `internal/engine/claude/testdata/{answer,kept,resumed,lost,terminated}.jsonl`. The working code is not
touched.

Stored: nothing. The recordings are files of the repository, read by tests only. Dependencies: none added, none
removed.

The delta adds one requirement and modifies none, so that it does not depend on the order in which the open change
`outside-recorded`, which adds the requirement of the two earlier recordings to the same spec, is archived.

How a recording is renewed: `design.md` holds the command, run on an installation whose CLI is signed in, and what
is removed from the output before it is kept. A new version of the CLI on production is recorded again before a fact
of it is relied on.

Deliberately absent:

- No recording of a tool call: the CLI calls a tool of Duq through Duq's bridge, which a CLI run apart from the core
  does not have. The lines of a tool use in the tests stay written by hand.
- No recording of a refused token, of a reached usage limit, of a cut-off answer, of a refusal, of a failed result, of
  a repeated call, of a cache read above zero: none was produced. Their tests keep their lines written by hand, and
  `no-credential` stays the recording of a CLI given no token.
- No recording of the model provider of the engine `native` and none of Telegram: this change is the Claude
  adapter's.
- No program that records, and no mechanism of recording in the working code.
- No change of the scenario `Pipeline: The Claude stream lines become reports` of `live-answer`, whose text names
  the lines of its test.
