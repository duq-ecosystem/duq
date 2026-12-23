## Why

A refactoring: nothing the owner observes changes. The review of second mechanisms of 22.12 named, in
`internal/agent`, the structs of the application's parts, the forwarders of the ledger and the two inputs of the
core's own that are handled alike. Checked against the code as it is now:

- **The parts are the requirement's, but one struct was a sixth.** The requirement in force
  `The application is made of parts with one duty each` (`architecture`, as `commands-apart` left it) names five:
  one keeps the journal and its fold, one takes what arrives, one leads the approvals, one runs the turns and the
  commands in the journal's order, one greets a version. The code held a sixth, `commands`, built only for `turns`
  and called only by `turns.run`, with the log, the channels and the ledger `turns` already holds. The runner runs
  the commands, as the requirement says; a struct of its own for that is the same part twice.
- **`ledger.fail` forwarded one call.** The requirement in force `Only the runner turns an ended context into a
  stop` (`telegram-text-turn`) says that one method of the turns writes a failed turn. That method is `turns.step`;
  `ledger.fail` stood between it and `ledger.append` and did nothing of its own.
- **The core's own input was built twice.** An input of the kind `version` and one of the kind `notice` are both
  addressed to the owner's account in the default channel, with the owner as the user and one text; `greet.go` and
  `notice.go` each wrote that address out. The two kinds stay two: the requirement in force `An input names its
  kind` (`input-types`) names both, and they differ in origin and in the mark the model sees.
- **The requirement of the parts names a file that is gone.** `telegram-text-turn` lists `tell.go`; the file is
  `notice.go` since `Tell` was removed.

## What Changes

- `commands.run` becomes `turns.command`, a method of the part that runs the turns; `turns` holds the commands of
  the core by name. Deleted: the type `commands`.
- `turns.step` appends the `turn.finished` of a failed turn itself. Deleted: `ledger.fail`.
- `place.input` returns the core's own input of a kind with a text, addressed to the owner; `greet` and `Notify`
  put what it returns.
- The requirement of the parts names `notice.go`.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `telegram-text-turn`: the requirement of the parts names the file of the core's notice as it is called.

## Impact

- Code: `internal/agent/{agent,command,turns,ledger,greet,notice}.go`.
- Nothing new is stored; the journal's events and their order are as before. No dependency, process, table or
  mechanism is added.

## Deliberately absent

- The parts `intake`, `greeter`, `approvals` and `turns` stay structs of their own: the requirement in force names
  each as a part with one duty, and each holds only what its duty needs.
- `state.lastGreeted`, `state.next`, `state.pending` and `state.approval` stay: the requirement in force
  `The application is made of parts with one duty each` (`telegram-text-turn`) forbids a part but the ledger to
  read a field of `state`, and these are how the parts read it.
- `answer.delivered` and `answer.withheld` stay two events with one fold: they are two facts of the journal, a
  sent answer and one not sent, and a turn is closed by either.
- The several channels of the application, `Parts.DefaultChannel` and the channels by name, stay: the capability
  `channels-one-path` states them.
