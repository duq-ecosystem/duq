## 1. The actions

- [ ] 1.1 `internal/connectors`, `internal/connectors/manager`: the actions return values; `text.go` words them;
      the commands and the tools use it, with every text of today unchanged (the existing tests stay green)
- [ ] 1.2 `enginecommand.Engines`, given to `enginecommand.New` by `cmd/duq`

## 2. The interface

- [ ] 2.1 `proto/duq/client/v1`, `buf generate` with `protoc-gen-connect-go`; `internal/client`: the handlers
      (scenarios "Pipeline: A method changes what a command shows", "Pipeline: A refusal is told as the action tells
      it")
- [ ] 2.2 The check of a request (scenario "Pipeline: The launch data decides"); what the channel adapter declares
      for it
- [ ] 2.3 The rule: the pairing test, the three-ways test, `depguard` (scenarios of "The three ways of an action
      cannot differ")
- [ ] 2.4 `channel.Clients` and the Telegram button; the messages of a key and of a sign-in (scenarios "Pipeline:
      The button opens the server in the client", "Pipeline: A sign-in is shown with the button"; the modified
      requirements of `external-connectors`)

## 3. The hub link

- [ ] 3.1 `internal/secrets`: `Hub` (scenario "Pipeline: The key of the hub link is named by its kind")
- [ ] 3.2 `internal/client/link`: the key, the id and the origin (scenarios of "The link id is derived from the
      installation's key")
- [ ] 3.3 `internal/client/link`: the dial, the HTTP/2 server, the dial again, the refusal (scenarios of "The
      installation holds its link to the hub" and of "What the core expects of the hub for the client")
- [ ] 3.4 `cmd/duq`: the link on the transport of the outside, the handlers on it, `DUQ_CLIENT_LAUNCH_AGE`
      (scenario "Pipeline: A wrong age of the launch data stops the core"); `deploy/.env.example`; `test/integration`

## 4. Documents

- [ ] 4.1 `docs/architecture.md` (`A-25`, the hub link), `docs/capabilities.md`, `AGENTS.md`, `README.md`

## 5. Checks

- [ ] 5.1 `go build ./...`, the linter, `buf lint`, `go test -short -race -count=1 ./...`,
      `go test -race -count=1 -v ./...`, `npx --yes @fission-ai/openspec@2.4.1 validate --all --strict`
- [ ] 5.2 Once the hub serves what the proposal lists: on production, the scenarios without `Pipeline:` of this
      change
