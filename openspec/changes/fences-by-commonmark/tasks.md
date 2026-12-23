Each task of section 1 is one turn of the cycle: the behaviour named becomes one test, the test is seen to fail for
the reason expected, then only the code that passes it and every earlier test is written.

## 1. The reader of a fence

- [x] 1.1 The lines of a block fenced by tildes, by four backticks or under three spaces get no two spaces, and a
  line that does not close a block is a line of its code: the test fails (the lines get two spaces); D-1 in
  `fences.take` and `fenceOf`
- [x] 1.2 A block fenced by tildes or by a longer fence that a cut falls in is closed and opened again by its own
  fence: the test fails (no closing line, or three backticks); D-2 in `cutMarkdown` and `openBlock`, the constant
  `fence` goes
- [x] 1.3 A block of any fence is cut into parts within the limit (D-3)
- [x] 1.4 A draft shows a block of tildes that is being written as its characters, and a finished block of four
  backticks as its Markdown: the test fails (the open fence is sent as Markdown)

## 2. Checks

- [x] 2.1 `go build ./...`, `go vet ./...`, the linter, `go test -short -race -count=1 ./...`,
  `openspec validate --all --strict`

## 3. Production and the archive

- [x] 3.1 Deploy, and verify on the production installation: the owner sends
  `Reply with only a code block fenced by ~~~ that holds three short lines of Python.` and the final message is one
  code block whose lines end with no space
- [ ] 3.2 Archive the change: `openspec-archive-change`
