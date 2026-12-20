## 1. The workflow

- [ ] 1.1 `.github/workflows/environment.yaml` (D-1): the trigger without `paths`, the step `Build and push` without
      the early end; the comments of the file say what it now does
- [ ] 1.2 `AGENTS.md`: the row of `.github/workflows/environment.yaml`

## 2. Checks

- [ ] 2.1 `npx --yes @fission-ai/openspec@2.4.1 validate --all --strict`
- [ ] 2.2 Pull request; the `Pipeline:` scenarios of the delta are read in the logs of the runs of `environment` on
      its branch; merged by rebase; the run of `master` completes within two minutes
