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

The tasks 3.1, 3.2, 3.3, 3.5 and 3.6, and of 3.4 `Pipeline: the push of a commit publishes the image its merge group
built` and `Pipeline: a push to master builds the image of master`, are removed: `ci-two-minutes` removed the CI
environment image with its caches and the artifact `image` of a merge group, and states anew which merge groups are
checked.

- [x] 3.4 The push the queue makes, the run 51236662085: `Pipeline: green push is deployed`, `Pipeline: a push to
  master is deployed within the limit` (the job `release` 24 s)
- [x] 3.7 `Pipeline: The image of a commit is built, published and released under one repository`: the release
  0.3.5.1, by the merge group 51340990895 and the push 51341483465
- [ ] 3.8 Archive the change after `pipeline-trust`, `pipeline-one-check` and `image-form-one-rule`:
  `openspec-archive-change`
