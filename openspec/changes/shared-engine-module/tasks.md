## 1. Delegate Duq engine wire layers to github.com/duq-ecosystem/engine

- [x] 1.1 Add `github.com/duq-ecosystem/engine v0.1.0` to `go.mod` and allow its packages in `.golangci.yaml`.
- [x] 1.2 Delegate `internal/engine/native` wire types, SSE streaming (`stream.go` removed), and HTTP status mapping to `github.com/duq-ecosystem/engine/native`.
- [x] 1.3 Delegate `internal/engine/antigravity` ACP helpers to `github.com/duq-ecosystem/engine/antigravity`.
- [x] 1.4 Delegate `internal/engine/claude` stream-json user block encoding to `github.com/duq-ecosystem/engine/claude`.
- [x] 1.5 Run `go test -race ./internal/engine/...` and `openspec validate --all --strict`.
