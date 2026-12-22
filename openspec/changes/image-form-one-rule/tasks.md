Each task of section 1 is one turn of the cycle: the scenario named becomes one test, the test is seen to fail for the
reason expected, then only the code that passes it and every earlier test is written.

## 1. The one function

- [x] 1.1 Refactor with the tests green: the cut of `Deploy` moves into `install.CommitImage` unchanged
- [x] 1.2 `Pipeline: The image of a commit is the repository of DUQ_IMAGE under the tag of the commit`: a regression
  test, green on the moved cut
- [x] 1.3 `Pipeline: An image that is not a repository and a tag is refused`: the test fails on the two images with
  a digest (`registry.example/owner/duq@sha256:abc123` and `registry.example/owner/duq:abc123` returned without an
  error); D-1, D-2 by `github.com/distribution/reference`, the import of `path` deleted
- [x] 1.4 `Pipeline: An image or a commit that is no reference is refused by name`: the two refusals of the library,
  a test of code already written by 1.3
- [x] 1.5 `builtImage` of `test/compose` calls `install.CommitImage`

## 2. The pipeline

- [x] 2.1 D-3: `.github/ci/product`; the steps `Names` and `Release` of `ci.yaml` call it; the row in `AGENTS.md`

## 3. Checks

- [x] 3.1 `go build ./...`, `go vet ./...`, the linter, `go test -short -race -count=1 ./...`,
  `openspec validate --all --strict`

## 4. The pipeline run and the archive

- [ ] 4.1 `Pipeline: The image of a commit is built, published and released under one repository`: the merge group
  and the push that merge this change, and the next release of a version
- [ ] 4.2 Archive the change: `openspec-archive-change`
