## 1. The headers

- [x] 1.1 Scenario "A required header not marked secret is asked for too": `asked`, `waiting` and `needsKey` by D-1;
      `Key` and `fill` without the branch of a value with no place for the key, and its test removed
- [x] 1.2 Scenario "A constant required header is sent as declared": `(*Manager).headers` (D-2), used at the
      connection, the refresh and the call of a tool
- [x] 1.3 Scenario "A server that fails is told with its cause": the test compares the whole text (D-3)
- [x] 1.4 The field `Secret` of a header, read by nothing, is removed from `connectors.Header` and `registry.Header`,
      with the registry's `isSecret`

## 2. Checks

- [x] 2.1 `go build ./...`, `go tool -modfile=tools/deps/go.mod golangci-lint run`,
      `go test -short -race -count=1 ./...`, `npx --yes @fission-ai/openspec@2.4.1 validate --all --strict`
- [ ] 2.2 Pull request, CI green, merged by rebase, deployed; the scenario "A server with a key is connected" is
      verified on production in the real Telegram with a server of the registry whose required header is not
      marked secret
