## 1. The reader of the configuration

- [x] 1.1 The test of `Pipeline: A variable the reader cannot reach refuses its struct`, seen to fail; D-1
- [x] 1.2 The test of `Pipeline: A variable of a nested struct that does not parse is named`, seen to fail; `fieldOf` (D-1)

## 2. The connectors' manager

- [x] 2.1 `resolution` returned by `Manager.connector` (D-2)
- [x] 2.2 `Dependencies` of `manager.New`; its callers (D-3)
- [x] 2.3 `bounded` and `told` of the sign-in, with the sign-in tests unchanged (D-4)

## 3. The installer

- [x] 3.1 `configured`, `readStatuses`, `handCredential`, `giveNodeKey`, `pairOwner`, `signInEngine` (D-5)

## 4. The checks

- [x] 4.1 The rows of `AGENTS.md`; build, vet, linter, unit tests, `openspec validate --all --strict`
