Each task of section 1 is one turn of the cycle: the test is seen to fail for the reason expected, then only the code
that passes it and every earlier test is written. The decision named is the one of `design.md`.

## 1. A command names its input

- [x] 1.1 Test `Pipeline: A command of the stack reads nothing of the installer's input`, in `test/compose`, seen
  failing: `Compose` of `--file - config` printed the configuration of the file the installer's input held
- [x] 1.2 D-1: `Stack.Compose` hands no input
- [x] 1.3 The same test of `Machine.Run`, with the program `cat` and a line in the installer's input, seen failing:
  the program printed the line
- [x] 1.4 D-1: `Machine.Run` hands no input
- [x] 1.5 D-2, D-3, a refactoring with the tests green: `Host.In` goes, `Stack.In` is the input of `Dialogue`,
  `program.host(dir)` with the filter of the environment in it, `program.deployment(dir)`, whose stack and machine
  the test of the environment reads too; the test of 1.3 goes with the input of a `Machine`; the comments of the
  ports and the row of `internal/install/compose` in `AGENTS.md`

## 2. Checks

- [x] 2.1 Build, vet, linter, `go test -short -race -count=1 ./...`, the image and
  `go test -race -count=1 ./test/compose/...`, `govulncheck`, `openspec validate --all --strict`; the count of
  working lines before and after, for the pull request

## 3. Production

- [ ] 3.1 `Pipeline: A deployment whose programs read no input deploys its commit`: the run of the merge group that
  deploys this change
- [ ] 3.2 Archive the change: `openspec-archive-change`
