## 1. Gaps the code must close

- [ ] 1.1 G-1: the ports `Stack` (`Compose`, `InCore`, `Status`, `Dialogue`) and `Machine` (`Run`, `Pull`, `CopyProgram`) in `internal/install`, implemented in `internal/install/compose`; the tests of `A status that is neither yes nor no stops the installer`, `An interrupted dialogue in the container ends the installer as an interruption`, `The installer of a runtime runs with the home directory it is given`, `The runtime's service is removed before the stack starts`, on a stack in memory
- [ ] 1.2 G-2: the port `Core` and its implementation; `internal/install` imports no `net/http`
- [x] 1.3 G-3: `Credential.Check` without the transport, bound in `cmd/duq`; the tests of `A credential the store keeps and the platform accepts is not asked for` and `The credential reaches the core on standard input only`
- [ ] 1.4 G-4: `Dialogue.Tell` on both screens; the test of `The forwarding line is told through the screen`
- [ ] 1.5 G-5: the styled screen built of a reader, a writer, a size and a colour profile; its tests without a kernel pseudo-terminal
- [ ] 1.6 G-6: `backoff.Retry` in `internal/node`; the test of `The pause of the node stops growing at the ceiling of the backoff`; `pause` and its `nolint` deleted
- [ ] 1.7 G-7: `duq deploy` refuses a `DUQ_IMAGE` without a tag
- [ ] 1.8 G-8: the tests of every package of the group at or under its budget, every scenario of the two specs still shown by a test or on production
- [ ] 1.9 G-9: the strict linter rules of the group's packages, each seen to refuse an import outside its list
- [ ] 1.10 The tests of the scenarios this change adds to behaviour that works: `A pairing status that is an error stops the installer`, `A default channel that is no adapter stops the installer`, `The image of the environment replaces the image of the installation`, `A node whose readiness fails ends with its error`
- [ ] 1.11 Build, linter, unit tests, integration tests, `test/compose`, `openspec validate --all --strict`; the count of working and test lines of every package of the group, before and after, in the pull request

## 2. Production

- [ ] 2.1 Verify on the production installation and on a clean machine every scenario of the two deltas whose title does not start with `Pipeline:`

## 3. Archive

- [ ] 3.1 Archive `structure-install` after `stack-file-tests`, `dead-weight`, `node-tunnel` and `install-app`: the requirements move into `openspec/specs/install` and `openspec/specs/node-link`
