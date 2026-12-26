## 1. Persona compiler and anchored compaction (`internal/persona`, `internal/agent`)

- [x] 1.1 Create `internal/persona` (`persona.go` and embedded section fragments) with `Capabilities`, `Marks`, `Compiled`, `Compile`, and byte-budget constants (`MaxAgentBytes = 3600`, `MaxTalkerBytes = 1200`), add strict `depguard` rules in `.golangci.yaml`, and cover all `Pipeline:` scenarios in `internal/persona/persona_test.go`
- [x] 1.2 Replace `internal/agent/system.md` with `internal/persona` compilation in `internal/agent` (`agent.go`, `context.go`, `ledger.go`), update `internal/agent/compaction.md` to 4-anchor epistemic compaction (`MaxCompactionBytes = 1100`), and verify byte-identical `Request.System` across turns and compactions in `internal/agent` unit tests

## 2. Owner language from pairing and inbound updates (`internal/channel`, `internal/identity`, `internal/migrations`)

- [x] 2.1 Add `Language` to `channel.Peer` and `channel.Inbound` and populate it from `From.LanguageCode` in `internal/channel/telegram` (`pairing.go`, `receive.go`) with unit tests
- [x] 2.2 Add migration `0019_owner_language.sql` (`users.language`), extend `identity.User` and `identity.Identity.SetLanguage` across `internal/identity`, `internal/identity/postgres`, `internal/identity/identitytest`, and `internal/pairing`, and cover contract and migration tests
- [x] 2.3 Update `internal/agent` (`intake.go`, `context.go`, `version.md`, `ledger.go`) to persist changed owner language tags on inbound messages/presses, expose `Snapshot.OwnerLanguage`, and prepend `[owner language: <tag>]` on `kindVersion` and `kindNotice` turns without mutating `Request.System`

## 3. Voice talker contour and approval announcements (`internal/voice/brain`) and documentation

- [x] 3.1 Update `internal/voice/brain` (`brain.go`, `brain_test.go`) to use `Snapshot.TalkerSystem`, move `ActiveTasks` from `Request.System` into the per-turn `[active tasks: ...]` user message header, and speak `NotifyApprovalDone` through `CheapEngine` in the owner's language with deterministic fallback
- [x] 3.2 Update `docs/capabilities.md` (`persona` status `done`), `docs/architecture.md`, and `AGENTS.md`, and run `openspec validate --all --strict`, `go test -race -count=1 ./...`, and `golangci-lint run`

## Production verification

- [ ] Verify PR CI finishes under two minutes with all checks, `mutation-diff`, and SonarQube Cloud green, merges to `master`, deploys to production, and passes live end-to-end Telegram and engine-switch (`claude` / `antigravity` / `native`) verification of Duq's functional persona (`Disagree & Commit` on a false premise followed by an explicit owner override, Russian responses without mascot gimmicks, and clean journal/DB `users.language` persistence) before archiving `persona`
