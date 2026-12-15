# Tasks

Each task is done test-first: the failing test of every scenario it names, seen failing for the right reason, then
the minimum code. Scenario names refer to the spec delta of this change.

## 1. One port

- [ ] 1.1 The double's `!run` (D-2); the standard runner and the single path of `delegate` (D-1): "Standard runner
  serves a domain made of files", "Standard runner reports the specialist's failed turn", "Standard runner refuses a
  request without the secret", "Domain with its own runner has no standard runner", "Delegation to a domain made of
  files goes through its runner"; every earlier scenario stays green.
- [ ] 1.2 Documents of D-3.

## 2. Production

- [ ] 2.1 Push; the pipeline is green; on production a delegation to `scout` is answered and the node's log has
  `run done` and `delegation done`.
