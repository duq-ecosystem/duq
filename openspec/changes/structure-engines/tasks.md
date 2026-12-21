## 1. The gaps

- [ ] 1.1 G-1: `adapter.Config` holds `Place` and `Provider`; `cmd/duq` fills each for its kind of adapter and reads
      `DUQ_ENGINE_COMMAND`, `DUQ_ENGINE_DIR` and `PATH` for an adapter with a runtime only; the test of
      `Pipeline: The native adapter is given no place of a runtime` first
- [ ] 1.2 G-2: `DUQ_ENGINE_COMMAND` and `DUQ_ENGINE_DIR` leave the core's service of `deploy/compose.yaml`; verified
      by `test/compose` and by `The core's container holds no runtime` on the production installation
- [ ] 1.3 G-3: the tests of `native`, `remote`, `mcpbridge`, `transcript`, `credentials/store`, `credentials/file`
      and `enginecommand` are cut to their numbers, one pull request per package, each stating the lines before and
      after and naming every scenario whose test it touched
- [ ] 1.4 G-4: the tests of `native`, `remote` and `cmd/duq` use the doubles of `internal/engine/enginetest`; their
      own doubles are deleted
- [ ] 1.5 G-5: the working code of `claude`, `antigravity`, `native` and `mcpbridge` is brought to its number;
      `allowsTool` keeps the form of a tool's name read from the production installation's log of a permission request
- [ ] 1.6 G-6: every `Pipeline:` scenario added by this change is read against the tests on `master`; a scenario no
      test shows gets its unit test beside the code

## 2. The archive

- [ ] 2.1 Each requirement of the eight deltas is read against `master` once the changes in flight and the gaps are
      merged, and corrected in this change where the code landed otherwise; when `stack-file-tests` is archived
      first, the two `REMOVED` entries of `engine-isolation` name its requirements `…, verified on the stack`
- [ ] 2.2 `openspec validate --all --strict`, then `openspec-archive-change` moves the requirements into
      `openspec/specs/`
