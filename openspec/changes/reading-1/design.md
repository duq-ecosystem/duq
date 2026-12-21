## Decisions

Each is a finding of the full reading; the executor reads the named place whole before it changes it, and stops
and reports when the place is not as described.

Code of `cmd/duq`:

- **D-1** An engine without a runtime reads only the variables it uses; `coreEngine` creates no directory. The
  executor first confirms that `internal/engine/native` reads neither `Config.Command` nor `Config.Dir`.
- **D-4** `credentials(adapter)` returns where an engine's sign-in is kept as a value (none, file, store); the
  caller opens the store when it is the store. No lazy function, no `nil` argument, no `//nolint:nilnil`, no
  closure that replaces the closing of the database. `runtimeAdapter` is renamed to what it returns. The function
  lies beside `RuntimeConfig` in `core.go`; it reads nothing of the configuration, so it is not a method.
- **D-5** `parts` is deleted; `core` is split by meaning: read and check the configuration, open what is outside,
  build, run. `server.run` builds its servers in a function of its own. `coreEngine` returns no closure that
  ignores its argument.
- **D-6** `channelStore` is deleted; its callers call `channelAdapter` and `openStore`.
- **D-7** `login --status` is wrapped in `interrupted` as `credential --status` is.
- **D-8** The cause is kept: `%w` for the channel registry's error in `channel.go`; the error of the database
  driver keeps its chain in `core.go`, and is made one line where it is printed.
- **D-9** `newRemoteEngine` in place of the method named as the type.

Tests of `cmd/duq`:

- **D-10** `credential_test.go`: `TestAKeptCredentialThePlatformRefusesIsAskedAgain` is renamed to what it shows
  (the status of a refused credential is 1); `TestTheCredentialStatusAndKeeping` becomes one test, the status of
  an accepted credential is 0; the tests whose name gives a condition without an outcome are renamed.
- **D-11** `engine_test.go`: `TestTheCoresEngineWithoutARuntimeRunsInItsProcess` and
  `TestTheRuntimeIsGivenThePathOfTheProgram` are deleted; `TestEngineHealthcheckOfAServingEngine` checks the exit of
  the serving run and shadows no package.
- **D-12** The assertion helpers of `cmd/duq/main_test.go` that these two files use are replaced by a comparison in
  the test. (The rest of `main_test.go` belongs to another part of the reading.)

Linter, pipeline, images:

- **D-13** `.golangci.yaml`: every reference `D-n` and `(input-types)` in a rule's description is replaced by the
  rule `A-*` of `docs/architecture.md` it enforces, or removed; `internal/command/*.go` is matched by one strict
  rule; the reading of the environment and `http.DefaultTransport` are allowed only in `cmd/*/main.go` (and where a
  program's `outside.go` builds the real transport), forbidden everywhere else without an exclusion by message text.
- **D-14** `ci.yaml`: the branch that skips `buf breaking` is deleted. The build of the environment image and its
  list of input files are one composite action `.github/actions/environment`, used by `ci.yaml` and
  `environment.yaml`; the image name of `DUQ_IMAGE` is read once per job into `env`.
- **D-17** Kept, with the reason: the deployment step that ends green when a newer push superseded it (the
  concurrency group orders the deployments and does not drop the older one); the dates given to the Go cache (the
  comment states the cost it avoids); the reaper image read by the environment workflow from the test library
  (the library reads no variable that names it); the Docker CLI image taken from Docker Hub (the pipeline's token
  may not create a new package of the mirror); the error of a runtime that could not be started named by
  `runtimeError` (the adapters that start it know no variable of the core).

Documents:

- **D-18** `AGENTS.md`: every cell of the column `Contents` is cut to what the path is and the traps an agent
  cannot derive from the code (who alone may import it, the one place of a fact); the retelling of the package's
  structure is deleted. The two rows broken across lines are mended.
- **D-19** `README.md`: the sentence about upgrading names its exception (an installation without an address is
  asked for it); no line is longer than 120.
