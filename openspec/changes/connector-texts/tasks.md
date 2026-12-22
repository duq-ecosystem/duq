Each task of section 1 is one turn of the cycle: the scenario named becomes one test, the test is seen to fail for
the reason expected, then only the code that passes it and every earlier test is written. The decision named is
the one of `design.md`; the number in brackets is the estimate of working lines.

## 1. The texts

- [x] 1.1 `Pipeline: The number of the tools set is told with its noun`; D-1: the function of `text.go` and the
  answer of `SetTools`; the expected texts of `manager_test.go`, `command_test.go` and `provider_test.go` that
  set one tool follow [6]
- [x] 1.2 `Pipeline: The card of setting tools is one line of Duq's`; D-2: `setToolsCard` reads the connector and
  returns the line; `setToolsText` stays the description only; `TestAllToolsAreNamedOnTheCard`
  asserts the line and the frozen arguments [5]
- [x] 1.3 `Pipeline: The card of setting the tools of a server that is not connected refuses` of
  `connector-hardening` and `Pipeline: All tools are named on the card` stay green (regression tests) [0]
- [x] 1.4 `Pipeline: The text of a connection of one tool counts it as one`; D-1: the text of a connection counts
  with the function; the expected texts of the connections of one tool follow [1]
- [x] 1.5 `Pipeline: A long list becomes the numbers of tools`: the description of `tool_search` counts one tool
  as `1 tool` (`internal/discovery`) [3]

## 2. Checks

- [x] 2.1 Build, linter, `go test -short -race -count=1 ./...`, `openspec validate --all --strict`; the count of
  working lines and of the linter's violations before and after, for the pull request

## 3. Production and the archive

- [ ] 3.1 Deploy, and verify on the production installation, in Telegram:
  `The owner sees what is set, and no text written for the model`, `The owner sets one tool by a command`,
  `Duq frees a server's tools on the owner's word`
- [ ] 3.2 Archive the change: `openspec-archive-change`
