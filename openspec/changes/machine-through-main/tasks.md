Each task of sections 1 and 2 is one turn of the cycle: the scenario named becomes one test, the test is seen to fail
for the reason expected, then only the code that passes it and every earlier test is written.

## 1. The node

- [x] 1.1 `Pipeline: A core the node cannot dial is told by the variable of its address`: the test does not compile
  (no `outside`, no field `open`); D-1
- [x] 1.2 `Pipeline: A node whose program has no path does not start`: with 1.1; D-2 and D-3: `host.Installation` is
  a directory, `host.InstallUnit` takes the executable
- [x] 1.3 The tests of `Node install fails loudly` stay green on an outside that fails the test at a dial

## 2. The core

- [x] 2.1 `Pipeline: The installer runs through the stack its outside gives`: the test of
  `Pipeline: The install directory is the directory of the program` does not compile (no field `stack`); D-4
- [x] 2.2 `Pipeline: A variable of Duq in the installer's environment reaches no program it starts` reads the
  descriptions the outside is given (a regression test)
- [x] 2.3 `Pipeline: The transport of the connectors closes an idle connection and bounds a handshake`: the test
  fails on the literal (both bounds are zero); D-5
- [x] 2.4 `Pipeline: A shared or reserved address is refused at the dial` asks the guard alone (a regression test)

## 3. Checks

- [x] 3.1 `AGENTS.md`: the rows of `cmd/duq`, `cmd/duq-node` and `internal/node/host`
- [x] 3.2 `go build ./...`, `go vet ./...`, the linter, `go test -short -race -count=1 ./...`,
  `openspec validate --all --strict`
- [x] 3.3 The checks of the pull request are green, and it is merged by rebase

## 4. Production and the archive

- [x] 4.1 Deploy, and verify on the production installation:
  `The unit of the node is installed and started as before the move` and
  `A switch of the engine in the chat keeps the image of the installation`
- [ ] 4.2 Archive the change: `openspec-archive-change`, after `ports-true`
