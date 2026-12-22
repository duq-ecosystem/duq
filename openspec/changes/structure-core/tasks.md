## 1. The specs

- [x] 1.1 The six deltas: behaviour re-read against the code, structure added (packages, ports, stored,
  configuration, libraries); `openspec validate --all --strict` passes

## 2. Gaps the code must close

- [x] 2.1 G-1: bring `cmd/duq` to the files of `design.md`, after `reading-1`, `reading-rest`,
  `install-app`, `edge-faults` and `small-wheels` are on `master`
- [x] 2.2 G-2: the environment of a program has one form, the `KEY=value` lines, read through
  `environment.Lookup` on `env.ToMap`; `program.env` as a field and `environment.variables` are deleted; `Parse`
  keeps its lookup for the channel port and the installer's check of a credential
- [x] 2.3 G-3: the test of `Pipeline: A node name outside the pattern stops the core`; the core refuses a
  `DUQ_NODE_NAME` that `nodes.ValidName` refuses

## 3. Production and archive

- [ ] 3.1 On the production installation: the scenarios of the deltas that are not `Pipeline:`
- [ ] 3.2 G-6 and the archive: `openspec-archive-change`; the purposes of `foundation` and `test-pyramid` lose the
  bus, NATS and JetStream
