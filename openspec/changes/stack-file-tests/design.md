## Decisions

- **D-1** Delete `deploy/compose_test.go` and `deploy/embed_test.go`; run `go mod tidy`.
- **D-2** `AGENTS.md`, under Never, beside the rule of `duq deploy`: no test that reads the text of
  `deploy/compose.yaml`, `deploy/.env.example` or `scripts/install.sh`.
