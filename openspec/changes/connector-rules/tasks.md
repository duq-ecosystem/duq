## 1. The rules

- [ ] 1.1 The tests of `A store keeps the states it is given` and `A refresh keeps the state of an unchanged tool`; D-1
  (stopped: the manager holds no lock of a connector, so the merge cannot leave the stores without losing a state
  set during a refresh)
- [x] 1.2 D-2, D-3, D-4, D-5, D-6, each with its test first where behaviour is new
- [ ] 1.2a R-1 … R-12 of the design, a test first where behaviour is new (all but the merge of R-6, which waits for
  D-1)
- [x] 1.3 Build, linter, unit tests, integration tests, `openspec validate --all --strict`; the count of working code before and after

## 2. Production

- [ ] 2.1 Deploy and verify `The owner's connectors work as before` on the production installation
