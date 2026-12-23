## Structure

- `internal/agent`: `Parts.EngineName` is the name of the engine `Parts.Engine` is; `New` refuses an empty one as it
  refuses an absent part. `repliedData` gains `Engine`, stored as `engine`. The state of the fold is built with the
  name; `state.reply` keeps the session of a `model.replied` whose `Engine` is that name and no session otherwise.
  `state.replied` builds the `model.replied` of a reply with the name, so the state alone writes and reads it.
  Nothing else of the fold changes: a failed turn, a compaction and an interrupted turn end the session as before.
- `cmd/duq`: `server.build` gives `setup.engineName`, read once from `DUQ_ENGINE`, as `Parts.EngineName`.
- The engine port, the adapters, `internal/engine/remote` and `proto/` are not touched: a session stays a string the
  agent does not read, and the engine's name stays a fact of the composition root.

## Decisions

- D-1. The issuer is recorded beside the session, in the event that records the session, and not inside the session's
  string and not in an event of the switch: one fact, one place, read by the one fold.
- D-2. The fold compares the name once, where it takes the session (`state.reply`). The request is built from the
  state as before.
- D-3. A `model.replied` of another engine leaves no session at all: an older session of the running engine does not
  hold the messages answered since by the other engine.

## Mechanisms

None added: no timer, retry, cache, table or flag. No dependency.
