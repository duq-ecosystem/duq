Each task of sections 1 to 3 is one turn of the cycle: the scenario named becomes one test, the test is seen to fail
for the reason expected, then only the code that passes it and every earlier test is written. A scenario marked
"regression" may pass on its first run. The tests are unit tests of `cmd/duq`: the core's function is called with an
outside of the test, its listeners and its HTTP requests are in memory, and nothing sleeps.

## 1. The run ends with its first cause

- [x] 1.1 `Pipeline: A part that fails ends a request under way`: the test fails (the core's function does not
  return: `Shutdown` waits for the health check); D-2 and D-3: the owner, the one context made before the servers,
  the closing, the outcome of a context
- [x] 1.2 `Pipeline: A stop while the agent starts is no error`: the test fails (the core's function returns the
  context's error); D-3. Regression if 1.1 passed it
- [x] 1.3 `Pipeline: A notice the journal does not take ends the core` (of `connector-error-kinds`) stays green;
  refactoring, the tests green: `untold`, `served`, `agentStopped` and the `select` go (D-3, D-4)
- [x] 1.4 `Pipeline: A stop answers the request under way and ends the core`; regression
- [x] 1.5 `Pipeline: A sign-in left begun is ended and told when the core starts`, `Pipeline: The core's log is lines of
  JSON` and `Pipeline: A database that cannot be opened stops the core with its error` stay green

## 2. The checks first

- [x] 2.1 `Pipeline: A core without a transport of the connectors opens no database`: the test fails (the database
  is opened); D-1, step 1
- [x] 2.2 `Pipeline: A credential the platform refuses stops the core before it listens`; regression; D-1, step 3:
  the check moves before the openings
- [x] 2.3 `Pipeline: A core whose agent cannot be built leaves nothing open`; regression (see the proposal, the
  price); refactoring, the tests green: the two `errors.Join(err, eng.Close())` of `server`, the `defer` and the
  `errors.Join` of `core` go (D-2); the comment of F24 goes with the function it stood on
- [x] 2.4 `Pipeline: A node listener that cannot be opened closes the HTTP listener`; regression; refactoring: D-5.
  `Pipeline: A node address that is no address stops the core` stays green

## 3. The service of the runtime

- [x] 3.1 `Pipeline: A service stopped before it serves ends without an error`: the test fails when `Stop` wins its
  race with `Serve` (`grpc.ErrServerStopped` is returned), seen with `-count`; D-6
- [x] 3.2 `Pipeline: A service whose listener fails ends with its error`; regression
- [x] 3.3 `Pipeline: A stop waits for the step` and the test of an address the service cannot listen at stay green

## 4. Checks

- [x] 4.1 `go build ./...`, the linter, `go test -short -race -count=1 ./...`, `govulncheck`, `gitleaks`,
  `openspec validate --all --strict`
- [x] 4.2 The description of the pull request gives, for `cmd/duq`, the lines of working code and the linter's
  findings before and after; the working code of `cmd/duq` and of `core.go` is not more than before, and
  `engine.go` is three lines more: D-6 adds the context, its wait and the deferred close
- [ ] 4.3 The checks of the pull request are green, and it is merged by rebase

## 5. Production

- [ ] 5.1 Deploy: the job `release` is green, and `GET /health` reports the commit
- [ ] 5.2 `Core stops on SIGTERM` and `A core stopped and started again serves the owner as before`
- [ ] 5.3 `The service of the runtime stops with the status 0`
- [ ] 5.4 Archive the change: `openspec-archive-change`, after the merged changes of `foundation` and
  `engine-isolation` before it
