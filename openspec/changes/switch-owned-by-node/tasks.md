Each task of sections 1 and 2 is one turn of the cycle: the scenario named becomes one test, the test is seen to fail
for the reason expected, then only the code that passes it and every earlier test is written.

## 1. The command asks the node for every name

- [x] 1.1 `Pipeline: The engine the core runs on is asked of the node`: a row of
  `TestTheEngineCommandAnswersEveryCall` fails (the node was asked nothing); D-1 and D-2 in `switchEngine`; the row
  `the_engine_the_core_runs_on_is_answered_without_the_node` goes
- [x] 1.2 `Pipeline: A switch to the engine the core runs on that fails is told`: a row of the same test, red with
  1.1
- [x] 1.3 `Pipeline: A switch cut short by the end of the core says nothing more`, `Pipeline: The node's error is
  told` and `Pipeline: A switch that did not restart the core is told` stay green (regression tests)

## 2. The node owns the switch

- [x] 2.1 `Pipeline: A switch goes on when its tunnel ends`: the test fails (the context of the switch ended with
  the tunnel); D-3: `node.Node`, `Run` builds the service with its context and its stop; `NewService` goes;
  `cmd/duq-node` gives `node.Node`
- [x] 2.2 The same scenario, its last line: the node logs `engine switched`; D-4
- [x] 2.3 `Pipeline: A switch that fails is logged by the node`: the test of a switch that fails reads the line
  `engine not switched`; D-4
- [x] 2.4 `Pipeline: A node that stops ends its switch` (a regression test)

## 3. Checks

- [x] 3.1 `go build ./...`, `go vet ./...`, the linter, `go test -short -race -count=1 ./...`,
  `openspec validate --all --strict`

## 4. Production and the archive

- [x] 4.1 Deploy, and verify on the production installation: `A switch from the chat is ended in the node's
  log`, `An unknown engine is refused in the chat`

The rest of 4.1 (`The engine Duq runs on is asked of the node`) is removed: `commands-are-inputs` replaced what it
expects by `The engine Duq runs on is answered at once`, verified on production by its task 5.1.

- [ ] 4.2 Archive the change after `commands-apart` and `node-ports`: `openspec-archive-change`
