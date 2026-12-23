## 1. Forms that decide nothing

- [x] 1.1 `Pipeline: An approved call whose provider fails is told to the model as an error` and the other cases of
  a press answered from its decision: the tests ask for `tool.executed` without `tool` and fail on the stored form;
  `toolExecutedData.Tool` is deleted
- [x] 1.2 `turn.text` without the clause of a command and of a press that decided nothing; the tests of a command's
  turn and of a press on a decided approval, which end with `answer.withheld`, pass before and after

## 2. Checks

- [x] 2.1 `go build ./...`, `go vet ./...`, the linter, `go test -short -race -count=1 ./...`,
  `openspec validate --all --strict`

## 3. Production

- [ ] 3.1 `An approved call is stored as these events`: on the production installation, the row `tool.executed` of
  an approved call holds `id`, `content` and `is_error`
