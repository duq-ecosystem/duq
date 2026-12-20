## 1. The channel

- [ ] 1.1 `internal/channel`: `Questions`, `Inbound.ReplyTo` (D-1)
- [ ] 1.2 `internal/channel/telegram`: `Ask` with `force_reply`, `ReplyTo` from `reply_to_message`, `Forget` by
      `deleteMessage`

## 2. The connectors

- [ ] 2.1 `Connector.Asked`, `Store.SetAsked`: the store in memory, its contract suite, the migration, the adapter
      of Postgres (scenario "A question outlives a restart")
- [ ] 2.2 `Manager`: the question where a connection stops, the two texts, `Answer` (scenarios "A required header
      not marked secret is asked for too", "A server that needs two values asks twice")
- [ ] 2.3 `internal/agent`: an answer of the owner to a question (scenarios "The key fills the declared value", "A
      key nobody asked for is refused"); the agent requires `Questions` of the default channel
- [ ] 2.4 `cmd/duq`: `ask` bound to the agent

## 3. Documents

- [ ] 3.1 `docs/architecture.md`, `AGENTS.md`, `README.md`

## 4. Checks

- [ ] 4.1 `go build ./...`, the linter, `go test -short -race -count=1 ./...`,
      `go test -race -count=1 -p 1 ./test/integration/...`, `openspec validate --all --strict`
- [ ] 4.2 After the deployment: scenarios "A server with a key is connected" and "A question opens its reply and the
      answer is removed" in the real Telegram on `antigravity`, `claude` and `native`
