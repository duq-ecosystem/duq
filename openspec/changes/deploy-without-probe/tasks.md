## 1. Change

- [x] 1.1 `.github/workflows/ci.yaml`: the step Deploy runs `duq deploy <hash>` only
- [x] 1.2 Spec delta of `foundation` without the probe's scenario

## 2. Checks

- [ ] 2.1 `openspec validate --all --strict` green; pull request, `ci` green, merged by rebase
- [ ] 2.2 The deployment of the merge commit is green and production reports its version
