## 1. Connector OAuth Provider Port & Persistence

- [x] 1.1 Add `OAuthProvider` to `connectors.Connector` and `Provider` to `connectors.OAuth`, plus migration `0026_connectors_oauth.sql`, `internal/connectors/postgres`, and `internal/connectors/connectorstest` with contract test `Pipeline: Store persists pre-registered OAuth provider metadata on connectors`.

## 2. Immediate Sign-In & Pre-Registered MCP OAuth Flow

- [x] 2.1 Update `internal/connectors/manager` (`vault.go`, `manager.go`) and `internal/connectors/mcp` (`client.go`, `oauth.go`) to authorize pre-registered OAuth connectors up front, apply `scopes`, `params`, and `token_url`, and cover `Pipeline: A pre-registered OAuth connector whose server lists tools without a token still signs in first`.
- [x] 2.2 Update `docs/capabilities.md` (`google-workspace` -> `done`) and verify `golangci-lint`, unit tests, `test/specs`, and `openspec validate --all --strict`.
