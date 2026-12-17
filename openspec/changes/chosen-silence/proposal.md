## Why

Today every input the owner sends gets a message back: a bare `/start`, a stray emoji, the same line sent ten times.
The project owner decided that Duq is not obliged to answer everything it receives: the model itself chooses, for every
input, to answer or to stay silent. Nothing is hidden from the model (a Telegram command reaches it as an ordinary
message, except the start signal of `start-signal`), and it may still write when it sees fit, for example when the
owner keeps sending noise.

## What Changes

- The system text tells the model that it may reply with exactly the marker `NO_REPLY` when an input needs no
  answer, and that its owner then gets no message.
- When the model's whole answer is the marker, ignoring letter case and surrounding white space, the core sends
  nothing to the channel and appends `answer.withheld` instead of `answer.delivered`.
- An answer that holds the marker together with other text is not silence; the core follows OpenClaw's rule: a first
  line that is the marker is removed, otherwise a last line that is the marker is removed, and a marker anywhere else
  is text the owner receives.
- An empty answer stays an error (`Turn failed: the engine returned no text.`); a failed turn is still reported.
- The version is not raised: the owner made this part of the current version.

## What is stored

One new event type in the table `events`, `answer.withheld`, with empty data: it closes a turn whose answer was the
marker, in the place `answer.delivered` closes a sent one. It exists so that the journal (`A-6`) records that Duq chose
silence, so that the turn is not delivered again after a restart, and so that the next turn may start. The model's
answer, the marker as the model wrote it, stays in that turn's `model.replied`; it is not copied into the new event.
No table, column or migration is added.

## What is deliberately absent

- No filter of inputs before the model: no command, emoji or repeated text is dropped by the channel adapter or the
  agent; the start signal, which is not an input, is the change `start-signal`'s.
- No forms of the marker beyond OpenClaw's: no punctuated, quoted, bracketed or translated marker, no second marker
  word (`[SILENT]`, `SILENT`, `NO REPLY`), no repair of a mistyped marker.
- No setting that turns silence off or on, and no count, limit or timer of silent turns.
- No change of the engine port or of any engine adapter: the marker is ordinary text to them.
- No change of the channel port or of the Telegram adapter: the channel is never called for a silent turn.
- No change of the compaction instruction: the summarising call gets the same system text and sees the marker as the
  model wrote it.
- No new failure: a silent turn is a successful turn.

## Capabilities

### New Capabilities

- `chosen-silence`: the model chooses to answer an input or to stay silent; what the owner receives in each case; the
  journal records a silent turn with `answer.withheld` in place of `answer.delivered`.

### Modified Capabilities

None. The requirement `The journal records every turn` of `architecture` states the events of an answered and
delivered turn and of a failed one; a silent turn is neither, and `chosen-silence` states its events.

## Impact

- `internal/agent/silence.go`: the marker and the rule that turns the model's answer into the text the owner is sent;
  its tests.
- `internal/agent/system.md`, `internal/agent/agent.go`: the system text names the marker from its one constant;
  `deliver` appends `answer.withheld` and sends nothing for a silent answer.
- `internal/agent/events.go`: the event type `answer.withheld` and its folding; its tests.
- `AGENTS.md`: the row of `internal/agent` names the silence marker.
- `docs/capabilities.md`: the row of `chosen-silence`.
