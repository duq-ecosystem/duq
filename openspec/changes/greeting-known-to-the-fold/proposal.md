## Why

The journal lost one `seq` at every start of the core. `greeter.greet` appended the input of the running version at
every start and left it to the journal to refuse the repeat by its unique origin. In Postgres the refused row has
already taken its number of the sequence of `events`, so every restart left a gap, and every start asked
`Version.Notes` for a text that was thrown away.

The origin is that the greeter asked the journal a question the application could answer itself: the fold reads
every `input.received` of the kind `version` and knew only the latest. Nothing the owner observes changes: a start
on a greeted version sent nothing before and sends nothing now.

## What Changes

- The fold keeps the versions of the inputs of the kind `version`, in order; the last is the last greeted version,
  as before.
- `greeter.greet` appends nothing and asks no notes when the running version is among them, whichever version was
  greeted last.
- The unique origin of the journal stays what it is for every input, a repeated message of a channel included; the
  greeting no longer leans on it.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `version-greeting`: `What version-greeting stores` says what makes a greeting happen once.

## Impact

- Code: `internal/agent/events.go`, `internal/agent/greet.go`.
- Stored: nothing changes; the same one `input.received` per greeted version. In memory, the fold holds the greeted
  versions, read from the journal at every start. No dependency, process, table or mechanism is added.

## Deliberately absent

- No number of `seq` already lost is given back, and the journal is not rewritten.
- A message of a channel handed over twice still costs a number: the journal's unique origin is the one thing that
  can tell that repeat, which arrives while the core runs.
