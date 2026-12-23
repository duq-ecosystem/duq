## Why

A refactoring: nothing the owner observes changes. A tool was called by two paths of `internal/approval`:

- a call the model makes in a step: `Gate.ForTurn` lists the provider's tools, the name is resolved among them, the
  arguments are compacted, and `call` runs the tool or records it as pending;
- a call the owner approved: `Gate.ExecuteApproved` gave the name and the arguments to the provider's own `Call`,
  past the list, past `call` and past the compaction (`internal/approval/approval.go`).

So the sentence "every tool call passes the gate" (`A-12`) was held by two pieces of code that had to agree, and a
rule added to one, as the compaction was, did not hold for the other.

## What Changes

- One function of the gate, `passing`, returns the provider's tools with the call that passes the gate; `call` is
  the one place a tool runs. What differs between a model's call and an approved one is one value, the decision of
  a call with consequences: `ForTurn` records it as pending, `ExecuteApproved` runs it.
- `ExecuteApproved` no longer calls the provider's `Call`.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `owner-approval`: the requirement `An approved call passes the gate by the path of every call` is added.

## Impact

Code: `internal/approval/approval.go`. The port `agent.Gate`, `internal/agent`, the engine port and its adapters
are not touched.

Stored: nothing changes.

Dependencies: none added, none removed.

Deliberately absent:

- No change of the engine port: see the design, D-2.
- No change of the events of an approved call, of its notice to the model, or of what a restart does with it.
