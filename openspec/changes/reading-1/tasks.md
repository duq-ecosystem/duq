## 1. The core's root

- [x] 1.1 The test of `A core on an engine without a runtime starts without the runtime's variables`; D-1
- [ ] 1.2 D-2 … D-9, the existing tests green after each (D-4 … D-9 done; D-2 and D-3 stopped, reasons in the pull request)
- [x] 1.3 D-10, D-11, D-12
- [ ] 1.4 D-13 … D-16, the linter and the pipeline's files; D-18, D-19 (all done but D-15, stopped: testcontainers-go v0.45.0 reads no variable of the reaper's image; and D-16, stopped: the pipeline's token may not create the package mirror/docker)
- [x] 1.5 Build, linter, unit tests, integration tests, `test/compose`, `openspec validate --all --strict`; the count of lines before and after

## 2. Production

- [ ] 2.1 Deploy and verify `The owner is answered and signs in to a server as before` on the production installation
