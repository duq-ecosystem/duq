## Context

`internal/agent` folds the journal into turns. The kind of an input (`message`, `approval`, `version`) is tested in
`state.received`, `turn.text`, `state.start` and `turn.seen`; only what precedes a step is a table (`turns.before`).

## Goals / Non-Goals

Goals: a kind of input added by one entry; every step written once. Non-goals: a new kind, a change of the journal.

## Decisions

**D-1. The table of kinds.** `events.go` declares `inputKind`, a struct of the functions that differ by kind:
`received func(*state, journal.Event)`, `text func(*turn) string`, `start` and `seen` with the signatures the present
branches need, each nil for a kind that does nothing there, and `before func(context.Context, *turn) (bool, error)`.
One map `map[kind]inputKind` is built where `turns.before` is built today and replaces it; the fold and the turns
read it. No function of the package compares `input.Kind` with a constant or switches on it; a kind the map does not
hold returns `unknownKindError`.

**D-2. One decision of an approval.** `approvals.decide(ctx, seq, ap, status) (bool, error)` resolves the card and
appends `approval.decided`, and reports whether the caller goes on (`false` on an error or an ended context, as the
two places do today). `prepare` and `closeUnanswered` call it.

**D-3. One start of a turn.** A method of the ledger appends `turn.started` for a turn not started. `turns.step`
calls it. The path of `prepare` for an approval that is no longer pending appends `turn.started` (when not started)
and `turn.finished` by one `appendAll`.

**D-4. One origin.** `origin(ch channel.Channel, id string) string` in `intake.go`; the three places call it.

**D-5. Choices through `send`.** `SendChoices` calls `c.send(ctx, chatID, format(text), markup)` and builds no
`SendRichMessageParams`. `draft.go` calls `plain(line)`.

## Risks / Trade-offs

A choice text longer than one rich message, refused by Telegram today, is sent as several messages with the buttons
under the last → that is how an answer and a card behave already.
