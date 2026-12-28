# Tasks: a2a-spec-guardian

- [x] 1. Author and validate OpenSpec change `a2a-spec-guardian` (`openspec validate --all --strict`).
- [x] 2. Add failing tests (RED) and implementation (GREEN) in `internal/connectors/a2a` for terminal `task_id` continuation in the same `context_id` and `IsError` handling of application-level `ErrUnsupportedOperation`.
- [x] 3. Update `internal/evals` (`CaseCoordinatorDelegation` and unit tests) to remove stale `@builder` role text and verify anti-drift spec-guardian steering alongside consult-on-doubt.
- [ ] 4. Pass all checks, merge PR (`<3m` CI), archive OpenSpec change, deploy `/opt/duq`, and run live `/opt/duq/duq eval` + live `target=evals` and live `duq-swarm` end-to-end verification.
