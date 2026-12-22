## 1. The analysis in the pipeline

- [x] 1.1 The job `analysis` of `ci.yaml`; D-1, D-2, D-4
- [x] 1.2 The automatic analysis of the project in SonarQube Cloud turned off; `Pipeline: A pull request is analysed
  by the pipeline` on the pull request of this change
- [x] 1.3 `AGENTS.md`: the row of `ci.yaml` and the boundary on how a branch reaches `master`
- [x] 1.4 The time of the job `analysis`, and of `check` before and after: `analysis` 46 to 57 s; the step Tests of
  `check` 45 to 50 s before the coverage and 40 s with it

## 2. The queue

- [x] 2.1 The required checks of `master` and the rule `merge_queue` of its ruleset; D-5
- [x] 2.2 `Pipeline: A pull request reaches master through the queue`, on a real pull request
