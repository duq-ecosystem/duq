The replays are tests of behaviour that already works: each passes on its first run.

## 1. The recordings

- [x] 1.1 On the production installation, Claude Code CLI 2.1.356, signed in: record `answer`, `kept`, `resumed`,
  `lost`, `terminated` in one-off containers of the service `engine`, as `design.md` states; remove the directory
  of the recording from the server
- [x] 1.2 Write `internal/engine/claude/testdata/<case>.jsonl`, stripped as `design.md` states; `gitleaks` over the
  result

## 2. The replays (`internal/engine/claude`)

- [x] 2.1 `Pipeline: A recorded answer of the Claude CLI is the reply`, for `answer` and `resumed`
- [x] 2.2 `Pipeline: The recorded CLI answers a second message of its session in the process of the first`
- [x] 2.3 `Pipeline: A recorded CLI ended while the model writes fails the step without a result`
- [x] 2.4 The tests of the sign-in and of the lost session replay `answer`; the constant `result` goes
- [x] 2.5 `play` of `contract_test.go` builds the stream of the suite from the lines of `resumed`

## 3. Checks

- [x] 3.1 `go build ./...`, `go vet ./...`, the linter, `go test -short -race -count=1 ./...`, `gitleaks`,
  `openspec validate --all --strict`

## 4. The archive

- [ ] 4.1 Archive the change: `openspec-archive-change`
