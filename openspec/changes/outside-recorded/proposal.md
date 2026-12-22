## Why

An audit of `master` found nine places where the code follows what a system outside Duq was supposed to do and not
what it was seen to do. The Antigravity adapter no longer has that defect: its tests replay recordings of the runtime
(`runtime-recorded`). The Claude adapter, the node's systemd unit and the reader of Telegram's fences have no
recording at all.

Of the nine, two were closed by other changes (`tool-result-content`: what the model reads of a tool's result;
`outside-values-checked`: a tool call index of the provider). This change takes what can be read without a sign-in:

- **The node's unit is written in a grammar nobody gave to systemd.** `duq-node install` writes both paths raw into
  `EnvironmentFile=` and `ExecStart=`. systemd 255 was given the unit of a directory `/opt/my duq %h`: it expands `%h`
  in both lines, splits `ExecStart=` at the space, and reports `Command /opt/my is not executable`. An installation
  in a directory with a space or a percent sign ends with a node that does not start.
- **A usage update of the Antigravity runtime without its counts is read as zeros.** Every recorded update that names
  `_meta.antigravity` holds `turnUsage`. An update without it moves the counts to zero without an error, the step
  reports the usage 0, and the compaction does not start. The error the adapter returns for an update it cannot read
  is only logged by the ACP library, so the step is answered with wrong numbers.
- **The Claude adapter's tests feed it lines written by hand.** Two of its outcomes can be read off the real CLI
  without a sign-in: a session the CLI does not have, and a CLI that has no credential it accepts.

## What Changes

- The unit's text is one function of its two paths, written as systemd reads them: a percent sign doubled in both,
  the executable one quoted item of the command line. The unit systemd read is kept under
  `internal/node/host/testdata/`, its first line naming the systemd that read it.
- **BREAKING** (what the owner observes on `antigravity`): a usage update that names `_meta.antigravity` without
  `turnUsage`, or whose value cannot be read, fails the step with its error. Before: the step was answered with a
  usage of zero, or of the prompt's sum.
- The output of the Claude Code CLI 2.1.335 is recorded for two cases and kept under
  `internal/engine/claude/testdata/`, the first line naming the CLI's version; the two tests whose stream a recording
  holds replay it in place of lines written by hand. A line of the CLI that is not JSON has a test.
- `design.md` lists, for every finding that needs a signed-in run or the owner's chat, the command to run, where, and
  what to capture. No code is written for them.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `foundation`: how the node's unit names its paths.
- `engine-isolation`: a usage update of the Antigravity runtime without its counts.
- `engine-claude`: the recordings of the Claude CLI and their replay.

## Impact

Code: `internal/node/host/unit.go` (`unitText`), `internal/engine/antigravity/runtime.go` (`SessionUpdate`,
`call.answer`). Tests and recordings: `internal/node/host`, `internal/engine/antigravity`, `internal/engine/claude`.

Stored: nothing. Dependencies: none added, none removed.

The deltas add requirements and modify none, so that they do not depend on the order in which the open changes
`runtime-contract`, `runtime-recorded` and `pipeline-trust`, which modify the same specs, are archived.

Deliberately absent:

- No refusal of an installation directory: systemd refuses an executable whose path holds a quotation mark, a
  backslash or a control character by itself, and its error names the path.
- No test that gives a unit to systemd in the pipeline: the CI environment image has no systemd, and a tool is not
  added for one line of a unit.
- No change of how the Antigravity adapter counts an update that repeats the last counts: no recording holds one.
- No change of the Claude adapter's code: every outcome it names that no recording holds yet (a refused token, a
  reached limit, a cut answer, a refusal, a failed result, a changed list of tools, the usage events) waits for the
  recordings of `design.md`. The lines written by hand for them stay until then.
- No change of the reader of Telegram's fences: the Bot API says only that rich Markdown is compatible with GitHub
  Flavored Markdown "where possible".
