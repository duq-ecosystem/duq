# Tasks

Each task is done test-first: the failing test of every scenario it names, seen failing for the right reason, then
the minimum code. Scenario names refer to the spec deltas of this change.

## 1. Agents and interface

- [ ] 1.1 `internal/agents` with `duq.md` and `analyst.md` (D-2); documents of D-1 and D-9.
- [ ] 1.2 The engine interface of D-3; callers and the adapter compile with it, behaviour unchanged.

## 2. Engine

- [ ] 2.1 The double's `!system` and `!delegate` (D-7); "Engine passes the system text", "Engine calls a tool of the
  tool server", "Engine reports a tool error", "Engine without a tool server has no tools" (D-4, D-8).

## 3. Node

- [ ] 3.1 The tool server (D-5): "Tool request without the secret is refused", "Unknown agent is refused", "The lead
  cannot be delegated to".
- [ ] 3.2 The lead's turn (D-6): "Lead gets its instructions and the list of specialists", "Delegated task is
  answered by the specialist", "Lead's conversation holds only its own messages", "Specialist does not see the
  conversation", "Specialist does not see an earlier delegation", "Specialist gets its own instructions", "Specialist
  cannot delegate", "Specialist's failed turn is reported"; "Tool permission is rejected" stays green.

## 4. Production

- [ ] 4.1 Push; the pipeline is green.
- [ ] 4.2 "Pipeline: production delegates a task".
