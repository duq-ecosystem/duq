## 1. The actions

- [ ] 1.1 `connectors`: the actions return values; `text.go` words them; the commands and the tools use it, with
      every text of today unchanged (the existing tests stay green)
- [ ] 1.2 `agent.Engines`: `Current` and `Switch`, used by `/engine`

## 2. The interface

- [ ] 2.1 `proto/duq/client/v1`, `buf generate` with `protoc-gen-connect-go`; `internal/client`: the handlers
      (scenarios "A method changes what a command shows", "A refusal is told as the action tells it")
- [ ] 2.2 The check of a request (scenario "The launch data decides"); what the channel adapter declares for it
- [ ] 2.3 The rule: the pairing test, the three-ways test, `depguard` (scenarios of "The three ways of an action
      cannot differ")
- [ ] 2.4 `channel.Clients` and the Telegram button; the messages of a key and of a sign-in (scenario "The button
      opens the server in the client"; the modified requirements of `external-connectors` and `connector-sign-in`)
- [ ] 2.5 `cmd/duq`: the handlers on the public listener, `DUQ_CLIENT_LAUNCH_AGE`

## 3. The address

- [ ] 3.1 `internal/install`: the one question with its offered address (`Options.Outbound`), the ports, the dropped
      variables (scenarios of `install`)
- [ ] 3.2 `deploy/compose.yaml` (the inline Caddyfile of `edge`), `deploy/.env.example`, `test/compose`, `test/integration`

## 4. Documents

- [ ] 4.1 `docs/architecture.md` (`A-25`, the address), `docs/capabilities.md`, `AGENTS.md`, `README.md`

## 5. Checks

- [ ] 5.1 `go build ./...`, the linter, `buf lint`, `go test -short -race -count=1 ./...`,
      `go test -race -count=1 -p 1 ./...`, `openspec validate --all --strict`
- [ ] 5.2 On production, after its ports 80 and 443 are free: the scenarios without `Pipeline:` of this change
