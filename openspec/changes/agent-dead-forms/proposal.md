## Why

A refactoring: nothing the owner observes changes. Two forms of `internal/agent` decide nothing:

- **`tool.executed` held the name of the tool, which nothing reads.** The tool and the arguments of an approved call
  are a fact of its `approval.requested`, found by the approval's identifier; the outcome repeated the name, and
  the fold never read it. One fact was stored in two places.
- **`turn.text` named two kinds of turn that send nothing, and the answer already said it.** A turn of a command and
  a turn of a press on an approval no longer pending end without a step, so they have no answer; `visible`, the one
  rule of what the owner sees of an answer, sends nothing of an empty one. The clause before it could not change
  the outcome. A press on an approval no longer pending was a special case in one place more than it needs: it is
  one where the press is found to answer nothing (`approvals.prepare`) and where the fold puts nothing of it into
  the context (`state.start`).

## What Changes

- `tool.executed` is stored as `{"id","content","is_error"}`. A `tool.executed` of an older journal, which holds
  `tool`, is read as before: the field is not read.
- `turn.text` is the failure of a failed turn, and otherwise what is seen of the answer.
- Deleted: the field `toolExecutedData.Tool`; the clause of `turn.text` for a command and for a press that decided
  nothing.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `owner-approval`: the stored form of `tool.executed` in `What owner-approval stores` and in `An approved call
  that fails is told to the model`.

## Requirements of open changes this change builds on

`An approved call that fails is told to the model` of `owner-approval` was last written by `foreign-text-framed`,
which is merged and not yet archived. It is taken here as that change left it, and only the stored form of
`tool.executed` differs. This change is archived after it.

## Impact

- Code: `internal/agent/events.go`, `internal/agent/approval.go`.
- Stored: the table `events` only, as before. The data of a new `tool.executed` no longer holds `tool`; no row is
  rewritten, and no migration is needed. No dependency, process, table or mechanism is added.

## Deliberately absent

- `approval.requested` keeps `channel`: `approvals.closeCard` clears a card through the channel it was shown in.
- A turn that ends without a step is still closed by the delivery, with `answer.withheld`: one place closes a turn,
  as `commands-are-inputs` decided.
