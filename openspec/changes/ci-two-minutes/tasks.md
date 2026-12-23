## 1. The pipeline

- [x] 1.1 One `ci.yaml`: every check once, side by side, stopped at two minutes
- [x] 1.2 `AGENTS.md` names the one file
- [x] 1.3 Verify on the runs of the pipeline: every scenario of the delta: on 23.12 the job `compile (check)` of the
  push of 15:08 was stopped at the limit and the run did not pass; the push of 15:47 ended in 80 s with its
  deployment; the merge groups of 15:42 and 15:46 took 15 s, that of 15:20, behind a moved `master`, 99 s with its
  checks

## 2. Archive

- [ ] 2.1 After `pipeline-trust`, `pipeline-one-check` and `master-writes-what-master-uses`: `openspec-archive-change`
