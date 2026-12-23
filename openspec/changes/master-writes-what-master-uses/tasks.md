Every scenario of this change is a `Pipeline:` scenario of the workflows themselves: it is verified by the runs
named, not by a test of the repository (no test reads the text of a workflow).

## 1. The pipeline

- [x] 1.1 D-1: the action `environment` names the image and the cache of `master` for `master` and its merge
  groups, and those of the branches for every other run
- [x] 1.2 D-2: the workflow `environment` runs for a push to `master`; the step that copies the upstream images
  runs for a branch only
- [x] 1.3 D-3: `check` holds `packages: read`, and a merge group keeps its image as the artifact `image`; the step
  `Publish` of `release` publishes it before `Deploy`
- [x] 1.4 `AGENTS.md`: the rows of `ci.yaml`, `environment.yaml` and `.github/actions/environment`

## 2. Checks

- [x] 2.1 `go build ./...`, `go vet ./...`, the linter, `go test -short -race -count=1 ./...`,
  `openspec validate --all --strict`

## 3. The runs that verify

This change edits a comment of `build/ci/Dockerfile`, an input of the image, so its own runs are those of a change
of the environment.

- [ ] 3.1 The push of this change's branch: `Pipeline: a branch that changes a dependency builds the image` (the
  tag `branch-<hash>`), `Pipeline: a dependency change rebuilds only the last stage` (the cache `branch` exported)
- [ ] 3.2 The run of this pull request: `Pipeline: The checks of a pull request and of a merge group hold a token
  that reads`, the half of a pull request; `Pipeline: a pull request that changes the environment builds its own`
  and `Pipeline: a pull request reads the environment cache`, by the run that starts before 3.1 ends
- [ ] 3.3 The merge group of this pull request: `Pipeline: A merge group is checked, and neither published nor
  deployed`, `Pipeline: a merge group that changes the environment builds its own`, the half of a merge group of
  3.2
- [ ] 3.4 The push the queue makes: `Pipeline: the push of a commit publishes the image its merge group built`,
  `Pipeline: green push is deployed`, `Pipeline: a push to master is deployed within the limit`,
  `Pipeline: a push to master builds the image of master`
- [ ] 3.5 The next pull request merged: `Pipeline: a pull request and its merge group run in different images`,
  `Pipeline: a branch that changes a copied file builds the image anew`
- [ ] 3.6 `Pipeline: a branch that changes no copied file builds nothing anew`: a push that changes only files
  under `openspec/`
- [ ] 3.7 `Pipeline: The image of a commit is built, published and released under one repository`: the next release
  of a version
- [ ] 3.8 Archive the change after `pipeline-trust`, `pipeline-one-check` and `image-form-one-rule`:
  `openspec-archive-change`
