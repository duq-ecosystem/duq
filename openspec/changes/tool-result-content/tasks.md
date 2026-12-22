Each task of section 1 is one turn of the cycle: the scenario named becomes one test, the test is seen to fail for
the reason expected, then only the code that passes it and every earlier test is written.

## 1. What the model reads

- [x] 1.1 The MCP specification of a tool's result read and quoted in the design, before the code
- [x] 1.2 `Pipeline: Every kind of content is its line`: the contents of
  `TestCallSendsTheToolAndReturnsTheTextOfTheResult` take the link's name, the binary resource and the new lines;
  the test fails by the marks `[resource_link]` and `[resource]`; D-2, D-3 in `read`, which replaces `text` and the
  loop of `Call`
- [x] 1.3 `Pipeline: Structured content alone is its JSON`: a row of `TestTheModelReadsAResultWithStructuredContent`
  fails by the empty text; D-4
- [x] 1.4 `Pipeline: Structured content beside content is not read` (a regression test: a row of the same table)
- [x] 1.5 `Pipeline: A result that holds nothing is the empty text` (a regression test: a row of the same table)
- [x] 1.6 `Pipeline: An embedded resource without a resource is the server's failure`: the test fails by the
  mark `[resource]` returned as a result; D-5
- [x] 1.7 `Pipeline: A long result of structured content is cut`: a row of `TestALongResultIsCut` (red with
  1.3, green by the same code: the bound is where it was)

## 2. Checks

- [x] 2.1 `go build ./...`, `go vet ./...`, the linter, `go test -short -race -count=1 ./...`,
  `openspec validate --all --strict`

## 3. The archive

- [ ] 3.1 Archive the change: `openspec-archive-change`
