## 1. The specs

- [x] 1.1 The six deltas: behaviour re-read against the code, structure added (packages, ports, stored,
  configuration, libraries, budget); `openspec validate --all --strict` passes

## 2. Gaps the code must close

- [ ] 2.1 G-1: bring `cmd/duq` to the files and the 1 183 lines of `design.md`, after `reading-1`, `reading-rest`,
  `install-app`, `edge-faults` and `small-wheels` are on `master`
- [x] 2.2 G-2: the environment of a program has one form, the `KEY=value` lines, read through
  `environment.Lookup` on `env.ToMap`; `program.env` as a field and `environment.variables` are deleted; `Parse`
  keeps its lookup for the channel port and the installer's check of a credential
- [x] 2.3 G-3: the test of `Pipeline: A node name outside the pattern stops the core`; the core refuses a
  `DUQ_NODE_NAME` that `nodes.ValidName` refuses
- [ ] 2.4 G-4: the tests of `cmd/duq`, `internal/api`, `internal/environment`, `internal/atomicfile`,
  `internal/secrets/postgres`, `internal/pairing`, `internal/version` and `internal/models` are cut to their
  numbers, losing no scenario
- [ ] 2.5 G-5: `internal/journal/journaltest`, `internal/identity/identitytest`, `internal/secrets/secretstest`,
  `internal/tools/toolstest` and `test/integration` are cut to their numbers

## 3. Production and archive

- [ ] 3.1 On the production installation: the scenarios of the deltas that are not `Pipeline:`, and the count of
  lines of the six budgets on the commit it runs
- [ ] 3.2 G-6 and the archive: `openspec-archive-change`; the purposes of `foundation` and `test-pyramid` lose the
  bus, NATS and JetStream
