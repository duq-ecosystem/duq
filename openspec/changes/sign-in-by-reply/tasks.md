## 1. The sign-in

- [ ] 1.1 `internal/connectors/mcp`: dynamic registration only, the return address of the configuration (D-1)
- [ ] 1.2 `SignIns`: the question, `Return` and its texts; `ServeHTTP`, `page`, `ClientDocument` deleted (scenarios
      of the two modified requirements)
- [ ] 1.3 `internal/agent`: an answer to a sign-in's question goes to `Return` past the journal
- [ ] 1.4 `cmd/duq`: `public.go` deleted, `DUQ_CONNECTORS_SIGNIN_REDIRECT` read and checked (scenario "A return
      address off the loopback stops the core")

## 2. The stack and the installer

- [ ] 2.1 `internal/install`: `public.go` deleted, the profile, the dropped variables (scenario "The variables of
      the public address are dropped")
- [ ] 2.2 `deploy/compose.yaml`, `deploy/.env.example`, `.github/workflows/environment.yaml` (Caddy's image),
      `test/compose` (scenario "The stack has no web server"), `test/integration`

## 3. Documents

- [ ] 3.1 `docs/architecture.md`, `AGENTS.md`, `README.md`

## 4. Checks

- [ ] 4.1 `go build ./...`, the linter, `go test -short -race -count=1 ./...`, `go test -race -count=1 -p 1 ./...`,
      `openspec validate --all --strict`
- [ ] 4.2 After the deployment: the web server's site and certificate of the former address removed on production;
      scenarios "The owner signs in to a server from the chat", "A tool of a signed-in server answers" and "Nothing
      of Duq is reachable from outside" in the real Telegram on `antigravity`, `claude` and `native`
