## 1. Unify Room Configuration & Remove Session-Gating Leftovers

- [x] 1.1 Default active group/topic `channel`, `address`, `parent_address`, and `title` in `manage_chats` (`action: "configure"`) via `turnPlace` (refusing blocked chats/parents), remove `configure_this_chat` and `extraToolProvider`, and update `internal/persona/agent.md`.
- [x] 1.2 Switch `writeSource` voice `reply_modes: text,voice` in `internal/agent/context.go` from `isOwnerSession()` to `isOwnerTurn()`, update `Parts.ChatTools` comment in `internal/agent/agent.go`, and pass failing-first unit/pipeline tests, `golangci-lint`, and `gremlins` diff mutation checks.

## Production verification

- [ ] 2.1 Deploy to production (`CI/CD <= 3m`) and verify `duqcore-duq-1` health on the new revision.
