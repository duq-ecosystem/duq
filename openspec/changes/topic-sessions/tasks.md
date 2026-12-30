# Tasks: topic-sessions

- [x] 1. Add `ParentAddress` to `channel.Inbound` and `identity.ChatPolicy`, `(Channel, Address)` to `triggers.Trigger`, and schema migration `internal/migrations/0024_topic_sessions.sql`.
- [x] 2. Update `internal/channel/telegram` to emit `ParentAddress` and route both group forum topics and private bot DM topics, and update `internal/identity/postgres` and `identitytest.AllowlistContract` for `parent_address`.
- [x] 3. Persist `(channel, address)` in `internal/triggers/postgres` and `triggerstest.Contract`, and wire target resolution and `Trigger`-carrying `Fire` in `internal/triggers/runner`.
- [x] 4. Remove all `"/topic/"` string parsing from `internal/agent`, add `"topic:<channel>:<address>"` owner topic sessions, session-scope pending approvals, execute targeted `triggers` in-session with external-only group trigger tools in `cmd/duq`, and verify on live production (`A-13`).
