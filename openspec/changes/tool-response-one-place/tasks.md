Each task of section 1 is one turn of the cycle: the scenario named becomes one test, the test is seen to fail for the
reason expected, then only the code that passes it and every earlier test is written.

## 1. The message of a tool's response

- [x] 1.1 `Pipeline: A tool's error is marked in the call that follows the tool`: the test fails (the content alone);
  D-1 and D-2 as `toolMessage` in `wire.go`, called by `runToolCalls` for a tool that ran
- [x] 1.2 `Pipeline: Arguments that are not JSON are answered as an error`: the text of
  `TestTheNativeEngineAnswersAMalformedToolCall`
- [x] 1.3 `Pipeline: A tool's error is marked the same way in the replayed history`: the text of
  `TestNativeEngineReplaysToolHistory` fails; `replayToolMessage` calls `toolMessage`
- [x] 1.4 `Pipeline: The native engine tells the model the tool is unknown` of `runtime-contract`: its test fails with
  the mark in the text; `runToolCalls` calls `toolMessage` for `tools.UnknownTool`, and the last literal is deleted

## 2. Checks

- [x] 2.1 `go build ./...`, `go vet ./...`, the linter, `go test -short -race -count=1 ./...`,
  `openspec validate --all --strict`

## 3. The archive

- [ ] 3.1 Archive the change: `openspec-archive-change`
