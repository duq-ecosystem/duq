## Why

The owner found every capability spec wrong on 21.12.2026: a spec states what the owner observes and says nothing
of how the code is built, so an implementer is left to decide the packages, the ports, the stored forms and the
size himself. The eight specs of the group `agent` (`internal/agent`, `internal/approval`, `internal/command/**`)
are rewritten to the form every spec must have: behaviour re-read against the code, then packages, ports, what is
stored, configuration, libraries and a budget of lines.

## What Changes

- Behaviour: every requirement of the eight specs was re-read against the code. Eleven are replaced, each because
  it was wrong or demanded a test that shows nothing; `design.md` lists them with the reason. No capability the
  owner observes is dropped.
- Structure: fifty-five requirements are added that state the target shape of the packages, as the changes in
  flight leave them: the packages and their imports, the ports `command.Command`, `agent.Gate` and
  `approval.Recorder` with their Go signatures, the functions the application offers, the table `events` and the
  stored form of every event, the variables with their types, the libraries, and the lines of working code and of
  tests per package.
- Two behaviours the code has and no spec stated are added to `owner-approval`: how the gate freezes a call's
  arguments, and what an approved call that cannot run does.
- This change writes specs only. The code that does not yet have the stated shape is listed in `design.md` under
  "Gaps the code must close", one task each.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `telegram-text-turn`: the application, its parts, the journal's table and the events of a turn.
- `context-compaction`: where the compaction lives, the summary's block, `agent.Limits`.
- `prompt-cache`: the one context assembly and the one value of a call's usage.
- `chosen-silence`: the marker and its rule in one file.
- `start-signal`: the port `command`, its values, the engine command's constructor.
- `version-greeting`: `agent.Version`, the input of a version as the one stored fact.
- `owner-approval`: the gate's package, the two ports, the four events, and behaviour made exact.
- `live-answer`: the drafter and what ends a model call when a draft fails.

## Impact

Code: none in this change. Stored: nothing new; the table `events` exists because the journal is the one place of
the conversation (`A-6`), and it and the JSON of its rows are stated as they are. Dependencies: none. Deliberately
absent: no new check, pipeline step, key, variable or mechanism; the budget is read in a pull request's
description, as it is today, and no program enforces it.
