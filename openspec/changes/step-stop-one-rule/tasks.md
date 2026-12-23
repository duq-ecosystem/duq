The change alters nothing the owner observes: it is a refactoring, with the tests of `internal/engine/...` green
before and after, and one new behaviour of the remote client under a test written first.

## 1. The rule

- [x] 1.1 `engine.Stopped`, under a test written first; the comment of `Engine.Step` (D-1)
- [x] 1.2 `step.Timed` calls it (D-1)
- [x] 1.3 `remote.Client.Step` calls it once, under a test written first of a tool that fails once the caller has
  stopped; `sendRequest` and `receiveRun` read no context (D-2)

## 2. The failure of a tool

- [x] 2.1 `Bridge.Taken` returns the failure of the step and `Bridge.Offer` takes what stops it, under the test of
  the failing provider rewritten first (D-3)
- [x] 2.2 `Kept.Run` reads the failure from `Taken` (D-3)

## 3. Checks

- [x] 3.1 `go build ./...`, `go vet ./...`, the linter, `go test -short -race -count=1 ./...`,
  `openspec validate --all --strict`

## 4. The archive

- [ ] 4.1 Archive the change: `openspec-archive-change`
