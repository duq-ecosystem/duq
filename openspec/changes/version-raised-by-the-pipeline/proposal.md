## Why

The version stood at `0.0.0.5` from 18.12 while 995 commits, three capabilities and dozens of fixes reached `master`
and production. Nothing was broken in the pipeline: it releases a version the moment `internal/version/VERSION`
changes. The origin is that the change of `VERSION` and the notes are a hand edit no pull request is made to do, and
that nothing in the repository says, per change, whether the owner observes it. The rule of which part of the
version rises was written only in `CONTRIBUTING.md`, outside the spec, and nothing applied it.

## What Changes

- **A commit states its kind in its subject.** The subject is `<type>(<change>): <sentence>`, Conventional Commits
  with the scope required: `feat` completes a capability, `improve` improves one, `fix` fixes a defect; `refactor`,
  `test`, `docs`, `spec`, `ci`, `build` and `chore` are not observed by the owner. **BREAKING** for every open pull
  request: the convention in force, `<change>: <sentence>`, gains the type in front.
- **A released commit carries its note in its body**: the body of a `feat`, `improve` or `fix`, without its
  trailers, is what Duq tells its owner about the version.
- **The pipeline refuses a commit outside the template**, on every pull request and merge group (commitlint), and
  the refusal ends with the template.
- **The pipeline raises the version and releases.** After a push to `master` it takes the first released commit that
  waits, and opens, as the project's GitHub App, the release pull request: `VERSION` with `minor` (`feat`), `patch`
  (`improve`) or `fix` (`fix`) raised by one and the lower parts at `0`, the commit's note as
  `internal/version/notes/<version>.md`. It puts the pull request into the merge queue; its merge is released by the
  requirement in force, unchanged, and opens the release of the next commit that waits. Each released commit is a
  release of its own.
- **The rule has one place for the writer**: the section "Commit messages" of `AGENTS.md`, with a worked example of
  each kind; `CONTRIBUTING.md` and the template of a pull request refer to it. A capability is something new the
  user can do, not a row of `docs/capabilities.md` (the owner's ruling of 23.12).
- `major` stays the owner's word: a pull request that writes `VERSION` and the notes by hand is still released.

Deliberately absent: a file per change, labels of pull requests, a check of the title of a pull request,
`CHANGELOG.md`, release branches, a version derived from tags, a commit pushed to `master` past the queue, a bypass
actor of the ruleset, a change of `internal/version`.

## What is stored

No table. The kind and the note of a change are kept in its commit. The version and the notes of a version are kept
in `internal/version`, as before, written by the release pull request. Which commit a release took is kept in the
trailer `Released` of the release's commit.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `foundation`: the template of a commit message and its check, the part of the version a type raises, the release
  pull request.

## Impact

Files: `commitlint.config.mjs`, `.github/ci/raise`, `.github/workflows/ci.yaml` (the step `Commits`, the job
`raise`), `.github/ci/in-environment`, `build/ci/Dockerfile` (commitlint 21.3.0), `AGENTS.md`, `CONTRIBUTING.md`,
`.github/PULL_REQUEST_TEMPLATE.md`. New dependency of the pipeline: `@commitlint/cli`; new Action:
`actions/create-github-app-token`.

Outside the repository, by the owner: the GitHub App `duq-release` and its two values in the environment
`production` (`design.md`, The GitHub App).
