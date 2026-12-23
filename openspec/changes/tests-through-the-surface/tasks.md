## 1. The tests ask the behaviour

- [x] 1.1 `TestTheOwnerIsSentWhatIsVisibleOfAnAnswer`: every case of `TestVisible`, each a turn of the agent in
  memory; regression, green on its first run
- [x] 1.2 `TestPipelineTheDraftNeverShowsTheMarker`: every case, each a turn whose engine reports the answer as it
  stands; regression, green on its first run
- [x] 1.3 `TestPipelineNoPrefixOfAnAnswerDraftsAnUnfinishedConstruct` reads what `Draft` and `Send` send;
  regression, green on its first run

## 2. Checks

- [x] 2.1 `go build ./...`, `go vet ./...`, the linter, `go test -short -race -count=1 ./...`,
  `openspec validate --all --strict`
