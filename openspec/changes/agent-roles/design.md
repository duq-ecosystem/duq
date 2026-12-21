## Context

`internal/agent` is 1 410 lines in seven files; the files already follow the duties, the type does not: every
function is a method of `Agent` or of `state` and reaches every field. `Agent` holds `*approval.Gate` and calls
`discovery.New`.

## Goals / Non-Goals

Goal: each type of the package has one reason to change and holds only what it uses (S, I); the agent depends on
what the gate and the discovery offer (D); a new kind of input or type of event is a new entry of a table (O). The
behaviour, the events, the texts and the log lines stay as they are. Non-goal: fewer lines, new packages, a change
of the journal's fold.

## Decisions

### D-1. The types

All in the package `internal/agent`; none exported but `Agent`, `Parts`, `Limits`, `Version`, `Note`, `Gate`.

1. `ledger` (`ledger.go`): the journal, the fold `state`, the wake channel, the log. It alone appends to the journal
   and folds it: `put` (an input, a duplicate origin ignored, the wake), `append` (one event of a turn, then the
   fold), `appendAll` (several events, then the fold), `refresh`.
2. `intake` (`intake.go`): the identity, the commands by name, the owner's place (the default channel's name and the
   owner's address in it), the ledger. `receive`, `accept`, `choose`, `runCommand`, as today.
3. `approvals` (`approval.go`): the channels' `channel.Approvals` by name, the gate's `ExecuteApproved`, the owner's
   place, the ledger. `prepare`, `executeApproved`, `closeUnanswered`, `show`, `resolve`, `requestEvents`, as today.
4. `turns` (`turns.go`): the engine, the tools of a turn (D-2), the limits, the channels, the ledger, the
   approvals. `advance`, `step`, `runEngineStep`, `compact`, `deliver`, `deliverAnswer`, as today.
5. `greeter` (`greet.go`): the version, the owner's place and identifier, the ledger. `greet`, as today.
6. `Agent` (`agent.go`): `New` checks the parts and builds the five; `Start` reads the owner, folds the journal,
   clears the session of an unfinished turn and asks for the greeting; `Run` runs the loop of the turns and the
   receiving of every channel; `Tell` sends a text to the owner's place. The loop (`run`) stays with `Agent`: it
   waits for the wake or the greeting and calls the turns or the greeter.

The owner's place and identifier are one value set by `Start` and shared by pointer.

### D-2. The gate and the discovery by what they offer

`agent.Gate` is an interface: `ForTurn(approval.Recorder, func() string) tools.Provider` and
`ExecuteApproved(context.Context, approval.Pending) (tools.Result, error)`. `Parts.Gate` is of that type.
`Parts.Tools` is `func(tools.Provider) tools.Provider`, the wrapping of a turn's tools; `New` refuses its absence
as it refuses an absent part. `agent.Limits` loses `discovery.Limits`. `cmd/duq/core.go` gives
`approval.NewGate(...)` and a function that calls `discovery.New` with the limits of `DUQ_TOOLS_SEARCH_LIMIT` and
`DUQ_TOOLS_LISTING_LIMIT`. The rule of `.golangci.yaml` names `cmd/duq` as the one importer of
`internal/discovery`; `internal/agent` imports it no longer. `internal/agent` keeps importing `internal/approval`
for the values `Pending` and `Recorder`.

### D-3. The tables

1. `turns.before`: a map from the kind of an input to the function run before the turn's step, `func(ctx, *turn)
   (proceed bool, err error)`: `kindApproval` the approvals' `prepare`, `kindMessage` the approvals'
   `closeUnanswered`. `step` calls the entry of the turn's kind, when there is one, in place of its two `if`.
2. The fold: a map from the type of an event to its handler `func(*state, *turn, journal.Event) error` replaces the
   `switch` of `applyToTurn`; an absent type is the error `unknown event type %q` as today.

### D-4. The tests

The tests of `internal/agent` stay and stay green; a test changes only where the construction (`Parts`) or a
receiver it calls changed. One new test: `New` refuses `Parts` without `Tools` with `agent: no Tools`.

## Risks / Trade-offs

The count of lines grows by the declarations of the types. A wrong move of a method could change the order of the
appends of a turn; the existing tests of the turns and of the approvals assert that order.

## Migration Plan

None.

## Open Questions

None.
