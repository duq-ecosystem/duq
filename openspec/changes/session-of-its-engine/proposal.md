## Why

On the production installation, the first step after the owner switched the engine from `antigravity` to `claude`
logged, in the service `engine`, `No conversation found with session ID: <id>`: the Claude CLI was asked to resume a
session the Antigravity runtime had issued. The turn was answered, in a second process of the CLI, on a new session.

The cause is in the fold of the journal (`internal/agent/events.go`, `state.reply`): the session of the latest
`model.replied` is taken as the session of the next call whoever issued it. A session is a name inside one runtime;
the journal kept the name and not whose it is, so nothing could tell a session of the engine the core runs from a
session of another engine. The engine was then asked for a session it never issued, and answered only because every
adapter builds a session it does not have from the context, which is the requirement in force for a session the
runtime has lost (`Engine rebuilds a lost session`), not a way to learn whose a session is.

## What Changes

- `model.replied` records the engine that answered: the name `DUQ_ENGINE` gives the core.
- The next model call names the session of the latest `model.replied` only when the engine the core runs is the
  engine that `model.replied` records. After a switch of the engine the first call names no session and carries the
  context of the journal; its `model.replied` records the new engine and its session, which the calls after it name.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `telegram-text-turn`: the stored form of `model.replied`, and whose session a model call names.

## Requirements of open changes this change builds on

No change open on `master` adds, modifies or removes `The events of a turn have these stored forms`. `The model gets
the context from the journal` of `architecture`, which `runtime-contract`, still open, modifies, is left as it is: it
gives the call "the latest post-compaction session when any", and the requirement added here says when there is one.

## Impact

Code: `internal/agent/events.go` (`repliedData.Engine`; `state.reply` keeps the session of the engine the core runs),
`internal/agent/agent.go` (`Parts.EngineName`, refused when empty), `internal/agent/turns.go` (the `model.replied` is
built by the state, with the name), `cmd/duq/core.go` (the name it already gives the command `/engine` is given to
the agent).

Stored: the field `engine` of the `data` of `model.replied`, in the table `events`: the name of the engine adapter
that produced the reply. It exists because the session beside it is a name only that engine's runtime knows; it is
the one place that says whose the session is. No table, no column, no migration.

Dependencies: none added, none removed.

Deliberately absent:

- No event of a switch of the engine and no comparison of the engine at a start: the fold needs no moment of the
  switch, only the engine of each reply.
- No rewriting of the journal. A `model.replied` written before this change records no engine, so its session is
  nobody's: the first call after the deployment names no session, once, and builds one from the context.
- No change of an engine adapter: a session the runtime of the same engine has lost is still built again from the
  context, as `Engine rebuilds a lost session` requires.
- No session kept per engine: after a switch away and back, the session before the switch away holds none of the
  messages since, so it is not named either.
