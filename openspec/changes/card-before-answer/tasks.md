## 1. The card before the words

- [x] 1.1 `Pipeline: The card of a gated call is shown before the answer`: the test fails, the answer being sent
  first; `turns.deliver` shows the cards, then delivers the answer
- [x] 1.2 `Pipeline: A reply of tool calls without text sends only the card` and the test of a silent answer with a
  card: the tests ask for `approval.shown` before `answer.withheld` and fail on the order
- [x] 1.3 `Pipeline: A card cut short by the stop is left to the next start`: the test fails on the log
  `approval card not shown`; `approvals.show` logs once the journal holds the outcome

## 2. Checks

- [x] 2.1 `go build ./...`, `go vet ./...`, the linter, `go test -short -race -count=1 ./...`,
  `openspec validate --all --strict`

## 3. Production

- [x] 3.1 `The owner reads the card before Duq's words about it`
- [x] 3.2 `A turn the model ends with a tool call and no words shows only the card`
