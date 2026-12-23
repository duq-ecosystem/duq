## 1. The pipeline

- [x] 1.1 D-1, D-2, D-3: `commitlint.config.mjs`; commitlint in `build/ci/Dockerfile`; the step `Commits` of the job
  `check`; the head of the range through `.github/ci/in-environment`
- [x] 1.2 D-4 to D-7: `.github/ci/raise`, tried on a repository of its own; the job `raise` of a push to `master`
- [x] 1.3 `AGENTS.md` (the section "Commit messages", the rows of the new files), `CONTRIBUTING.md`,
  `.github/PULL_REQUEST_TEMPLATE.md`

## 2. Checks

- [x] 2.1 Build, vet, linter, `go test -short -race -count=1 ./...`, `openspec validate --all --strict`
- [x] 2.2 The run of this pull request: `check` green in the environment image built with commitlint, its step
  `Commits` green over this pull request's commit

## 3. Outside the repository

- [x] 3.1 The owner: the GitHub App `duq-release`, the variable `RELEASE_APP_CLIENT_ID` and the secret
  `RELEASE_APP_PRIVATE_KEY` of the environment `production`

## 4. The runs that verify

- [x] 4.1 `Pipeline: A commit of a merge group is checked as a commit of a pull request is`: the merge group of this
  pull request
- [x] 4.2 `Pipeline: A commit outside the template is refused with the template`,
  `Pipeline: The refusal of a commit names where the template is`, `Pipeline: A fix without a note is refused`: a
  pull request with such commits: pull request 346, closed once read
- [x] 4.3 `Pipeline: A commit the owner does not observe releases nothing`: the push of this pull request
- [x] 4.4 `Pipeline: A merged fix is released without anybody's action`: the release 0.3.5.1, by the pull request 338
- [x] 4.4.1 Left of 4.4: `Pipeline: A capability raises the second part and resets the lower ones`, `Pipeline: Two
  capabilities merged one after the other are two releases`: no `feat` has been merged yet; the script of the job
  `raise`, run on a copy of the repository with three such commits, raised 0.3.5.4 to 0.4.0.0, 0.5.0.0 and 0.6.0.0 with
  the note of each; closed by the owner's word of 23.12 that the checks are over
- [x] 4.5 Archive the change: `openspec-archive-change`
