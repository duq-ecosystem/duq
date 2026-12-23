## 1. The actions

- [x] 1.1 `internal/connectors`, `internal/connectors/manager`: the actions return values; `text.go` words them;
      the commands and the tools use it, with every text of today unchanged (the existing tests stay green)
- [x] 1.2 `enginecommand.Engines`, given to `enginecommand.New` by `cmd/duq`

## 2. The interface

- [x] 2.1 `proto/duq/client/v1`, `buf generate` with `protoc-gen-connect-go`; `internal/client`: the handlers
      (scenarios "Pipeline: A method changes what a command shows", "Pipeline: A refusal is told as the action tells
      it")
- [x] 2.2 The check of a request (scenario "Pipeline: The launch data decides"); what the channel adapter declares
      for it
- [x] 2.3 The rule: the pairing test, the three-ways test, `depguard` (scenarios of "The three ways of an action
      cannot differ")
- [x] 2.4 `channel.Clients` and the Telegram button; the messages of a key and of a sign-in (scenarios "Pipeline:
      The button opens the server in the client", "Pipeline: A sign-in is shown with the button"; the modified
      requirements of `external-connectors`)

## 3. Direct HTTPS

- [x] 3.1 `cmd/duq/outside.go`: `listenClientTLS` with `certmagic` (TLS-ALPN-01 and `shortlived` profile for IP
      hosts; scenario "Pipeline: IP hosts select the shortlived ACME profile")
- [x] 3.2 `cmd/duq/core.go`: `DUQ_CLIENT_ORIGIN`, `DUQ_CLIENT_ADDR`, `DUQ_CLIENT_CERT_DIR`,
      `DUQ_CLIENT_LAUNCH_AGE` (scenario "Pipeline: Wrong client configuration stops the core"); `deploy/.env.example`,
      `deploy/compose.yaml`, `Dockerfile`

## 4. Documents

- [x] 4.1 `docs/architecture.md` (`A-26`), `AGENTS.md`

## 5. Checks

- [x] 5.1 `go build ./...`, the linter, `buf lint`, `go test -race -count=1 ./...`,
      `npx --yes @fission-ai/openspec@2.4.1 validate --all --strict`
- [ ] 5.2 On production: verify the scenarios without `Pipeline:` of this change
