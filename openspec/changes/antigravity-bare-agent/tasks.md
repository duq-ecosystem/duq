## 1. The agent file

- [x] 1.1 `Pipeline: The agent file of the Antigravity CLI is written whole as before`: the test fails on the
  missing property; D-1

## 2. Checks

- [x] 2.1 `go build ./...`, the linter, `go test -short -race -count=1 ./...`, `openspec validate --all --strict`
- [x] 2.2 The adapter on a signed-in CLI 1.6.3, before and after: a step without tools, a step with a tool, a second
  turn in a kept session and a third in a loaded one; D-2

## 3. Production

- [x] 3.1 `Core answers through the Antigravity engine` on the production installation, with the input tokens of
  `model.replied` lower than before the change for the same first message: `hello` took 13188 on production on 23.12
  after the change; 14402, 23543, 25828 and 45905 before it, each on the context of its moment

## 4. The archive

- [ ] 4.1 Archive the change: `openspec-archive-change`, after `runtime-contract`
