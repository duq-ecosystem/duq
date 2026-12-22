## 1. The composition root

- [x] 1.1 The test of `Pipeline: The sign-in of an engine has one place`; `RuntimeConfig.credentials` (D-1)
- [x] 1.2 `core` opens its store by `openStore` (D-2)
- [x] 1.3 The test of `Pipeline: A person who sends the pairing code becomes the owner`; `internal/pairing`; `cmd/duq/pair.go` (D-3)

## 2. The installer

- [x] 2.1 `Environ` and `Transport` in the options; the screen takes the environment; the linter's forbidden calls under `internal/install` (D-4)
- [x] 2.2 `compose`, `starting`, `configure` take what they use (D-4)
- [x] 2.3 `runtimePath`, the one lookup of the adapter, `runCommand`, `inCore`, `interrupted`, `adapter.Runtime` (D-5)

## 3. The rules

- [x] 3.1 `A-2` and `A-3` of `docs/architecture.md`; the rule `ports` of `.golangci.yaml`; the rows of `AGENTS.md` (D-6)
- [x] 3.2 Build, linter, unit tests, integration tests, the stack tests of `test/compose`, `openspec validate --all --strict`; the count of working code before and after

## 4. Production

- [x] 4.1 Deploy and verify on the production installation the scenario `The owner switches the engine and back`
