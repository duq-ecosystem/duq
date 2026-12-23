Each task of section 1 is one turn of the cycle: the test is seen to fail for the reason expected, then only the code
that passes it and every earlier test is written. The decision named is the one of `design.md`.

## 1. A tool that is not offered is named

- [x] 1.1 Tests `Pipeline: The tools Duq offers of a list are chosen once` and
  `Pipeline: Connecting keeps the server and nothing of its tools`, seen failing: the text of the connection had no
  line `Not offered:`, and the list no line of a tool that is not offered
- [x] 1.2 D-1, D-2: `choose`, `choice`, `left`, `reading`; `lists` holds the choice
- [x] 1.3 D-3, D-4, D-5: the text of `connected`, the lines of `List`, the readers of the offered tools

## 2. Checks

- [x] 2.1 Build, vet, linter, `go test -short -race -count=1 ./...`, `openspec validate --all --strict`; the count of
  working lines before and after, for the pull request

## 3. Production

- [x] 3.1 `The owner is told which tools of a server Duq does not offer`: a server with such a tool is connected in
  Telegram, then `/connectors`
- [ ] 3.2 Archive the change: `openspec-archive-change`, after `tools-live-in-memory`
