Each task of Go logic is done by the cycle of TDD: the scenario's test first, seen to fail for the reason expected,
then the code. A removal is done with the tests green before and after. The estimate of working lines is in
`design.md`, by the task's number.

## 1. The pipeline

- [x] 1.1 Take out of the branch what the withdrawn design put in (D-1): the jobs `image` and `refresh`, the mode `master` of the action `environment`, `REGISTRY_TOKEN`, the permissions and the limit by the files of a push. `ci.yaml`, the action and `environment.yaml` are then what `master` holds but for tasks 1.5 to 1.7; `AGENTS.md` follows (`Pipeline: a push to master without its environment image fails at once`)
- [x] 1.7 `ci.yaml` (D-3): the step `Deploy` moves from `check` to the job `release`, after its checkout and before
  the step `Release`; `check` loses its `concurrency`. Verified by the run 50983124695 of `master` (`Pipeline: a push
  to master stays within the limit`: `check` 111 s, `release` 19 s; `Pipeline: green push is deployed`) and by the job
  `release` of the run 51002872152 run again (`Pipeline: A deployment run again leaves production on its commit`)

The rest of 1.7 (`Pipeline: A push whose checks are stopped by the limit deploys nothing`) is removed: a push to
`master` checks nothing since `ci-two-minutes`.

The task 1.6 (the merge group, `Pipeline: A merge group is checked and neither published nor deployed`) is removed:
`pipeline-one-check` replaced it, and `ci-two-minutes` now states which merge groups are checked, by `Pipeline: a
merge group of checked files is not checked again` and `Pipeline: a merge group of new files is checked`, which its
own task 1.3 verifies.

- [x] 1.5 The reaper (D-4): `TESTCONTAINERS_RYUK_DISABLED` in `TestMain` of `test/integration`; remove the reaper's lines of `environment.yaml` and `TESTCONTAINERS_HUB_IMAGE_NAME_PREFIX` of `in-environment`. Verified by the run of the pull request (`Pipeline: The tests pull no image the repository does not pin`)

## 2. The installer and the programs

- [x] 2.1 `internal/programs` (D-10) with its strict linter rule; replace the literals in `cmd/duq`, `cmd/duq-node`, `internal/install`, `internal/install/compose`, `internal/api`; remove `install.InterruptedStatus` and `api.HealthPath`. The existing tests stay green; `Pipeline: The installer asks a status the program answers` is the existing test of `test/compose` with a piped answer
- [x] 2.2 Test `Pipeline: A status that answers no ends with 3`, then `errStatus` with `programs.StatusNo`; the tests of `Pipeline: Credential status and keeping`, `Pipeline: A kept credential the platform refuses is asked again`, `Pipeline: Pairing status without an owner`, `Pipeline: The sign-in of a runtime needs no database`, `Pipeline: A signed-out engine answers its status with 3` expect 3
- [x] 2.3 Test `Pipeline: The exit status of Docker's own failure is not a no` in `test/compose`, by `Stack.Status` of a command that ends with each exit status, then `answer` for 3 alone
- [x] 2.4 Test `Pipeline: An interrupted pairing status ends as an interruption` in `test/integration`, on the built program with a real `SIGINT`, then `interrupted` around the status of `duq pair`; `run` makes the context once, as on `master`
- [x] 2.5 Test `Pipeline: A variable of Duq in the installer's environment reaches no program it starts`, then `machineEnvironment` in `cmd/duq/install.go`, used by `host`
- [x] 2.6 Remove `switchEnvironment`, the lookup of `installation` in `cmd/duq-node` and `TestTheSwitchIsGivenOnlyTheHomeDirectoryAndThePath`
- [x] 2.7 Test `Pipeline: A configuration that fails a check replaces neither file`, then the two `replace` calls adjacent at the end of `configure`
- [x] 2.8 Test `Pipeline: The node's program is taken out of the image`, then `CopyProgram(ctx, stderr, image, name, path)` and its two callers, the step's standard error given to it and its container removed also after an interruption; `install.sh` copies beside and renames
- [x] 2.9 Test `Pipeline: The install directory is the directory of the program`, then remove `--dir` and its two checks from `cmd/duq/install.go`, from `install.Deploy`, from `install.sh` and from the tests of `test/compose`
- [x] 2.10 Test `Install with a missing environment file` and `Pipeline: Install with an environment file that is a directory`, then the two causes in `cmd/duq-node/install.go`
- [x] 2.11 `.env.example`: `DUQ_ENGINE_URL=` empty and the comment that names `DUQ_DIR` and the credential's variable; `coreEnv` of `test/integration` gives the address itself
- [x] 2.12 The stack test of D-9 (`Pipeline: The services beside the core become healthy on the real Docker Compose`): Postgres and the service `engine`, no other service. Measured on the runner of the pull request (the test 3.86 to 4.51 s) and against the last green run of `master` (94 s of steps); the numbers are in the pull request. Seen to fail with a health check of `compose.yaml` broken by hand, and to pass with the file as it is
- [x] 2.13 Test `Pipeline: A copy of a program interrupted while its container is created leaves no container`, then the container named for the copy before `docker create` and removed by that name on every path

## 3. Code that goes

- [x] 3.1 Remove `exitError`; `answer` and `ended` read the `*exec.ExitError`
- [x] 3.2 `cmd/duq/switch.go` builds `SwitchOptions` without `installation`
- [x] 3.3 Remove `--external-id`, `pairByIdentifier`, `pairing.OwnerByIdentifier` and their tests; the test of `Owner is paired by the link` in `cmd/duq` also expects the flag refused; remove `withOwner` and `TestCtrlCAtTheKeyQuestionOfTheInstallerPrintsOneLine` of `test/compose`; the test of `Pipeline: The person who sends the code becomes the owner` is the existing test of `Owner`
- [x] 3.4 `program.withStore` in `cmd/duq/database.go`, called by the credential's status and keeping, the node's key, the core and the pairing, which loses the struct `pairer` and `program.pairing`; `paired` and `configuredEngine` of `login.go` keep their own opening, for the reasons of the design
- [x] 3.5 `(*Plain).until` and its three callers; `For`, `ForPairing` and `ForSignIn` keep their own choice of the screen (design)
- [x] 3.6 `.golangci.yaml` (D-11a): each double keeps its rule `<port>-double` and each adapter of Postgres its rule `<port>-postgres`, with only what `AGENTS.md` names for it; the rules `doubles` and `postgres-adapters` go; `unnamed` names every package by its path, without the pattern `!**/internal/**/*test/*.go`. A probe directory `internal/<port>/<port>test` without a rule is seen to fail the linter (`Pipeline: A new directory of doubles without a rule fails the linter`) before the probe is removed
- [x] 3.7 `.github/ci/in-environment`: remove `--env GITHUB_SHA`
- [x] 3.8 `Pipeline: Message without the code does not pair`, by the test `TestPipelineMessageWithoutTheCodeDoesNotPair` of `internal/channel/telegram`; it is not run on the production installation

## 4. Documents and checks

- [x] 4.1 `AGENTS.md` (the rows of `ci.yaml`, `environment.yaml`, `in-environment`, `scripts/install.sh`, `internal/programs`, `internal/pairing`, `cmd/duq`, `cmd/duq-node`, `test/compose`), `docs/architecture.md` (`A-2`, `A-9`), `README.md` where the install command or a status is told
- [x] 4.2 Build, the linter, `go test -short -race -count=1 ./...`, `go test -race -count=1 -v ./...`, `openspec validate --all --strict`
- [x] 4.3 `openspec-verify-change`: the code does what the deltas say and nothing more; the working lines added and removed, counted, go into the description of the pull request

## 5. Deployment and production

- [x] 5.1 Merge by rebase; the run of `master` publishes in `check` and deploys in `release`; the `Pipeline:`
  scenarios of task 1.7 are read off its runs. From the push to the end of `Deploy`, by the jobs API: the first three
  pushes were not deployed (50978744287 and 50982373099 failed in `Deploy`, 50982371190 was stopped at two minutes in
  `check`); the next two took 158 s (50983124695) and 128 s (50983738299)

The rest of 5.1 (the numbers written to the owner, question 1 of the proposal) is removed: the owner's rule of
`ci-two-minutes` answers the question, two minutes from the push to production.

- [x] 5.2 On the production installation: `Stack refuses a missing variable`, `Install with a relative path`, `Install with a missing environment file`, `Install without the flag`, `Install with an unknown flag`, `Install with an extra argument`, `Install into a missing unit directory`, `Install when the unit cannot replace its target`
- [x] 5.2.1 `Stack starts from the example configuration`: the list of its published ports
- [x] 5.2.2 Of 5.2: `Install when systemctl fails`: seen on production on 23.12, run by a user `systemctl` refuses
- [x] 5.3 On the production installation: `Login status of a signed-in runtime`, `An installation is the files of its directory`, `The install command run again replaces the program whole`, `A partly downloaded install script does nothing`, `A switch of the engine in the chat keeps the image of the installation`
- [x] 5.3.1 `Signed-in engine is not signed in again`
- [x] 5.3.2 Of 5.3: `Refused token signs the engine out`: seen on production on 23.12 with a made-up token in the
  place of the kept one. `Engine with a revoked key is signed out` is verified once, by the task 5.3 of
  `status-of-the-store`, which states it anew
- [x] 5.5 A defect found in 5.1 to 5.4 is fixed, by a test first, before the change is called done
- [ ] 5.6 Archive `pipeline-trust` after `structure-install`, `structure-core`, `structure-engines` and `claude-token-question`

The task 5.4 (the scenarios of a clean installation) is removed, not done by the owner's decision: no installation on a separate machine.
