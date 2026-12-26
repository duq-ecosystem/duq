## 1. Declarative `kinds` table and `keepTurns` hygiene (`internal/agent`)

- [x] 1.1 Replace scattered `kind` switches/checks in `internal/agent/events.go`, `turns.go`, and `context.go` with declarative `kinds` (`kindSpec` map)
- [x] 1.2 Track silent autonomous turns (`autonomous && answer.withheld && !requestedApproval`) in `internal/agent/events.go` and preserve `keepTurns` non-silent turns in `internal/agent/context.go` (`trimKeptTurns`)

## 2. Startup version signal, persona protocol, and verification

- [x] 2.1 Replace `internal/agent/version.md` prose with `[startup: version %s]` (`greet.go`) and add `[startup: version <v>]` and `[trigger ...]` protocol rules to `internal/persona/agent.md` within `persona.MaxAgentBytes` (`3600` bytes)
- [x] 2.2 Add unit tests in `internal/agent/proactive_test.go` covering declarative `kinds`, default-channel draft streaming on autonomous turns, startup version signal, and `keepTurns` hygiene

## Production verification

- [ ] Verify PR CI completes under three minutes with all checks, `mutation-diff`, and SonarQube Cloud green, merges to `master`, deploys to production, verifies live proactive/silent trigger behavior and default-channel streaming, and archives `proactive-messages`
