## 1. Tool Discovery Group Notes

- [x] 1.1 Add `Note string` to `tools.Group` in `internal/tools/tools.go` and render ` [<note>]` on unread, full, and count-collapsed `Servers:` lines in `internal/discovery/discovery.go` when non-empty.
- [x] 1.2 Add `TestPipelineGroupNotesAppearOnUnreadFullAndCollapsedServerLines` in `internal/discovery/discovery_test.go`.

## 2. OAuth Account Visibility Across Discovery & Managing Tools

- [x] 2.1 Populate `Group.Note` and `Group.Instructions` with connected OAuth accounts (preserving any upstream MCP instructions) and update `connectors_list`, `connectors_connect`, and `connectors_remove` descriptions in `internal/connectors/manager/provider.go`.
- [x] 2.2 Add unit and cold-session pipeline tests in `internal/connectors/manager/accounts_test.go` and `cmd/duq/google_workspace_test.go` verifying fresh-session visibility across `tool_search`, `tool_describe`, and `connectors_list`.
- [x] 2.3 Run `openspec validate --all --strict`, `go test -race`, and `golangci-lint run ./...`.

## Production verification

- [ ] 3.1 Deploy to production and verify in a cold isolated trigger session (zero chat history, zero email addresses in prompt) that Duq discovers both connected Google accounts on its own and calls Gmail tools on each account separately.
