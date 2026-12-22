Each task of section 1 is one turn of the cycle: the scenario named becomes one test, the test is seen to fail for
the reason expected, then only the code that passes it and every earlier test is written.

## 1. The marker line

- [x] 1.1 `Pipeline: The rule of the marker by rows`: the rows of `TestVisible` with white space after a leading
  marker line, a carriage return, white space before it, a blank line before it, both ends, a marker line in the middle, two leading marker lines, and marker lines alone fail (the marker is
  returned); the rows of a punctuated marker and a marker inside a line pass
- [x] 1.2 `Pipeline: The draft never shows the marker`: the same rows of `draftOf` fail, and the row of a beginning
  of the marker after other text
- [x] 1.3 D-1, D-2, D-3: `marker` and `visible` in `silence.go`; `turn.text` and `draftOf` ask `visible`;
  `shown`, `trailingSilence` and `held` are deleted with the test of `held`
- [x] 1.4 `Pipeline: The beginning of the marker is held back` stays green (a regression test)

## 2. Checks

- [x] 2.1 `go build ./...`, `go vet ./...`, the linter, `go test -short -race -count=1 ./...`,
  `openspec validate --all --strict`

## 3. Production and the archive

- [x] 3.1 Deploy, and verify on the production installation: `A marker line above an answer is not shown`,
  `A leading marker line is removed`, `A trailing marker line is removed`, `A marker line in the middle is removed`, `A marker inside a line is text`,
  `A punctuated marker is text`, `A silent answer shows no text`,
  `The marker works on an installation without a variable of it`
- [ ] 3.2 Archive the change: `openspec-archive-change`
