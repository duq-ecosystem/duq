Every scenario of this change is a `Pipeline:` scenario of the workflow itself: it is verified by the runs named, not
by a test of the repository (no test reads the text of a workflow).

## 1. The pipeline

- [x] 1.1 D-1, D-2: `check` runs for a pull request and a merge group; the merge group publishes; `release` has no
  `needs`; the mode `pull` of the environment action goes
- [x] 1.2 D-3, D-4: `analysis` finds the run whose coverage it reads, and skips a fork
- [x] 1.3 D-5: `GORACE` goes from `ci.yaml`, `in-environment`, `programs_test.go`, and the exclusion from
  `.golangci.yaml`
- [x] 1.4 D-6: the stage `warm` compiles the tests with `-coverpkg=./...`
- [x] 1.5 `AGENTS.md`: the row of `ci.yaml`; the rows of the three pipeline files that stood twice

## 2. Checks

- [x] 2.1 Build, vet, linter, `go test -short -race -count=1 ./...`, `govulncheck`,
  `openspec validate --all --strict`
- [x] 2.2 The run 50989867114 of the pull request 209: `check` and `analysis` green, the step `Tests` 49 s, where the
  runs of the hours around it took 37 to 66 s

The rest of 2.2 (the environment image built with the new warm-up) is removed: `ci-two-minutes` removed the image.

## 3. The runs that verify

- [x] 3.1 The merge group of this pull request: `Pipeline: A merge group is checked and published, and not
  deployed`, `Pipeline: a green merge group publishes the image`
- [x] 3.2 The push the queue makes: `Pipeline: passing push is green`,
  `Pipeline: a push to master is deployed within the limit`, `Pipeline: green push is deployed`,
  `Pipeline: Master is analysed with the coverage of its merge group`
- [x] 3.3 `Pipeline: A deployment run again leaves production on its commit`: the job `release` of the run 51002872152
  of `master` run again
- [ ] 3.4 Archive the change after `pipeline-trust`: `openspec-archive-change`
