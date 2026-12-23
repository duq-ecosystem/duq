The code starts after `install-address` is merged into `master`; the branch is rebased on it first, and the place
of D-1 is read as it is then. Each task of sections 1 and 2 is one turn of the cycle: the scenario named becomes
one test, the test is seen to fail for the reason expected, then only the code that passes it and every earlier
test is written. The decision named is the one of `design.md`; the number in brackets is the estimate of working
lines.

## 1. The project

- [x] 1.1 `Pipeline: A new installation under a taken project name is refused before a question`; D-1: the stack
  in memory of `internal/install/stack_test.go` answers `ls` with the lines it is given; the function, its call
  and the constant of the variable's name [17]
- [x] 1.2 `Pipeline: A new installation under a free project name is installed` and
  `Pipeline: A name that only begins like a project's is free` (regression tests of 1.1: they may pass at once) [0]
- [x] 1.3 `Pipeline: An installation that holds its configuration does not read the projects` (a regression test) [0]
- [x] 1.4 `Pipeline: The real Compose keeps the containers of the project that was not entered`, in
  `test/compose`: the other project is one service of an image the test already has, removed by a cleanup [0]

## 2. The size

- [x] 2.1 `Pipeline: The QR code of the pairing follows the size of the terminal`; D-2: the wait's model keeps the
  size of the last `tea.WindowSizeMsg` and draws the QR code above its line by it; `Pair` in place of `Link` and
  `Wait`; the tests of the link call `Pair` [49]

## 3. Checks

- [x] 3.1 Build, linter, `go test -short -race -count=1 ./...`, the tests of `test/compose`, govulncheck,
  `openspec validate --all --strict`; the count of working lines and of the linter's violations before and after,
  for the pull request

## 4. Production and the archive

- [x] 4.1 Deploy; `An upgrade stays in the project of its installation`, by the install command run again on
  the server
- [x] 4.1.1 The same is seen in the run of the deployment: the job `release` of the run 51341483465 prints no line
  `Compose project` and ends its installation with `Duq is installed.`
- [x] 4.2 `The install command does not enter a project the machine already has`: on the production server, with
  `DUQ_DIR` set to an empty directory and `COMPOSE_PROJECT_NAME` set to the name of the installation's project;
  the identifiers of the containers are read by `docker ps` before and after, and the directory is removed
- [ ] 4.4 Archive the change: `openspec-archive-change`

The task 4.3 (`A clean installation shows the QR code of the pairing`) is removed, not done by the
owner's decision: no installation on a separate machine.
