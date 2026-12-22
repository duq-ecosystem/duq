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

## 5. The fresh reading

- [x] 5.1 `internal/tunnel` with the tunnel's metadata; `internal/nodes/link`, `internal/node` and their rules (D-6)
- [x] 5.2 The test of `Pipeline: The installer generates the store's key of the size it is given`, seen to fail;
  `secretspg.KeySize`, `install.Options.StoreKeySize` (D-7)
- [x] 5.3 `inputKind.before`, `inputKinds` kept by the state, its entries without field names, `turns.before` removed (D-8)
- [x] 5.4 `environment.Name` in `cmd/duq-node` (D-9)
- [x] 5.5 `install.ProgramDir` (D-10)
- [x] 5.6 Each rule of `.golangci.yaml` once (D-11)
- [x] 5.7 `A-2` of `docs/architecture.md`, the rows of `AGENTS.md`; build, vet, linter, unit, integration and stack
  tests, `openspec validate --all --strict`

## 6. The input of an Antigravity call

- [ ] 6.1 The test of `Pipeline: the Antigravity runtime's input excludes its cache, and the call's input includes it`,
  seen to fail; `usage` of `internal/engine/antigravity` adds the cache reads and writes to the input, its comment and
  the doc of `dialog.Usage` (D-12)
