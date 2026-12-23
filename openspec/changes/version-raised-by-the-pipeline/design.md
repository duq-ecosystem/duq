## Context

In force and not changed: four numbers `major.minor.patch.fix`; a tag without `v`; `internal/version/VERSION` the one
place of the version; `internal/version/notes/<version>.md` told to the owner by Duq and shown by the GitHub release;
no `CHANGELOG.md`; the job `release` releases a version that has no tag yet; every Action pinned by its commit; the
merge queue merges by rebase, so a pull request's own commits land on `master` rewritten, with no merge commit and no
squash; commit subjects are `<change>: <sentence>`.

The measure: one owner per fact, one path, a maintained tool over scripting of our own, nothing a person must
remember.

## Research (read 22.12.2026)

### How a pipeline learns the kind of a merged change

| Way | Where the fact lives | Read after a rebase merge | Refused on the pull request when absent | Seen in the diff |
|---|---|---|---|---|
| Commit convention | every commit subject | yes, one type per commit | yes, by a commit linter | no |
| Label of the pull request | GitHub, outside git | only through the API, commit to pull request | yes | no |
| Title of the pull request | GitHub, outside git | no: only a squash writes it into git | yes | no |
| A file per change | a tracked file | yes | yes | yes |

- Conventional Commits maps `fix` to PATCH, `feat` to MINOR and `BREAKING CHANGE` to MAJOR
  (https://www.conventionalcommits.org/en/v1.0.0/): three parts. release-please "assumes you are using Conventional
  Commit messages" and says "We highly recommend that you use squash-merges"
  (https://github.com/googleapis/release-please): with a rebase every commit of a pull request carries a type of its
  own, so the kind of one change is stated as many times as it has commits.
- release-drafter maps labels to a part (`version-resolver`) and finds the pull requests of a release through
  `associatedPullRequests` of each commit (https://github.com/release-drafter/release-drafter). GitHub's own generated
  release notes sort by label and compute no version
  (https://docs.github.com/en/repositories/releasing-projects-on-github/automatically-generated-release-notes). The
  event `merge_group` carries no pull request and no labels
  (https://docs.github.com/en/webhooks/webhook-events-and-payloads#merge_group), and a rebase "creates new commit
  SHAs"
  (https://docs.github.com/en/pull-requests/collaborating-with-pull-requests/incorporating-changes-from-a-pull-request/about-pull-request-merges).
- `amannn/action-semantic-pull-request` checks the title of a pull request and assumes a squash merge
  (https://github.com/amannn/action-semantic-pull-request).
- changesets keeps a Markdown file per change with its part and its text, because "Git is a bad place to store this
  information, as it discourages writing detailed change descriptions" (https://changesets.dev/guide/why); a pull
  request that releases nothing adds an empty one, `--empty`, "If you have CI that blocks merges without a changeset"
  (https://changesets.dev/guide/cli). towncrier does the same with news fragments, and `towncrier check` checks "if a
  feature branch adds at least one news fragment" (https://towncrier.readthedocs.io/en/stable/cli.html).

### Which tool takes four numbers

- Three numbers only: release-please (its strategies "determine how to increment a SemVer version",
  https://github.com/googleapis/release-please/blob/main/docs/customizing.md); semantic-release ("strictly following
  the Semantic Versioning specification", https://github.com/semantic-release/semantic-release); changesets (SemVer
  bump types, and "The only requirement is that the project has a `package.json`",
  https://github.com/changesets/changesets/blob/main/docs/guide/beyond-npm.md); changie and svu, which parse a version
  by `Masterminds/semver`, whose pattern has three numeric parts
  (https://github.com/miniscruff/changie/blob/main/core/utils.go,
  https://github.com/Masterminds/semver/blob/master/version.go); `git-cliff --bump`
  (https://git-cliff.org/docs/usage/bump-version/); GoReleaser, which "enforces semantic versioning and will error on
  non-compliant tags" (https://goreleaser.com/limitations/semver/).
- Go stamps the main module's version from a tag (https://go.dev/doc/go1.24) only when it "starts with the letter `v`,
  followed by a semantic version" (https://go.dev/ref/mod): the tag `0.1.0.0` is not one. The file stays the place of
  the version.
- Four numbers: towncrier takes the version as free text, `towncrier build --version=…`
  (https://towncrier.readthedocs.io/en/stable/tutorial.html), and writes one file per version when `single_file` is
  false, its `filename` rendered with `{version}` (https://towncrier.readthedocs.io/en/stable/configuration.html);
  release 26.9.0. bump-my-version parses a version by a regular expression of named parts, any number of them
  (https://callowayproject.github.io/bump-my-version/reference/configuration/global/); release 1.8.8.

### A release pull request or a release at every merge

- release-please: "Rather than continuously releasing what's landed to your default branch, release-please maintains
  Release PRs" (https://github.com/googleapis/release-please). The changesets action opens the pull request
  `Version Packages` the same way (https://github.com/changesets/action).
- semantic-release releases at every push and writes nothing back: committing during a release, "We strongly
  recommend against this practice" (https://semantic-release.gitbook.io/semantic-release/support/faq). Its version
  lives in tags alone.
- Trunk-based development releases from the trunk (https://trunkbaseddevelopment.com/); the author of git-flow: "If
  your team is doing continuous delivery of software, I would suggest to adopt a much simpler workflow"
  (https://nvie.com/posts/a-successful-git-branching-model/). This repository is on the trunk with short branches;
  nothing of the branching changes.

### What writes to a protected `master`

- A pull request opened with `GITHUB_TOKEN` starts its workflows only after a person approves them; to avoid it, "use
  a GitHub App installation access token or a personal access token"
  (https://docs.github.com/en/actions/concepts/security/github_token). The same is told by
  `peter-evans/create-pull-request`
  (https://github.com/peter-evans/create-pull-request/blob/main/docs/concepts-guidelines.md).
- `actions/create-github-app-token` is GitHub's own Action for such a token; release 3.5.0.
- With auto-merge on, GitHub "adds the pull request to the queue when requirements are met"
  (https://docs.github.com/en/pull-requests/collaborating-with-pull-requests/incorporating-changes-from-a-pull-request/merging-a-pull-request-with-a-merge-queue).
- This repository today: the ruleset of `master` has no bypass actor; Actions may not create pull requests; the only
  secret beside the deployment's is the analysis token.

### The commit message as the carrier

- Conventional Commits 1.0.0: the subject is `<type>[optional scope]: <description>`; "types other than `fix:` and
  `feat:` are allowed"; a body follows one blank line after the description, and footers follow the body, each "a
  word token, followed by either a `:<space>` or `<space>#` separator, followed by a string value (this is inspired
  by the git trailer convention)" (https://www.conventionalcommits.org/en/v1.0.0/#specification).
- git reads trailers itself: `git interpret-trailers` treats as trailers the lines `key: value` of the last
  paragraph of a message (https://git-scm.com/docs/git-interpret-trailers), and `git log --format='%(trailers)'`
  prints them (https://git-scm.com/docs/pretty-formats). So "the body without its trailers" is what git gives, with
  no parser of ours.
- commitlint (https://commitlint.js.org/, release 21.3.0) checks a range of commits, `commitlint --from <base> --to
  <head>`, takes its rules from a file of the repository, a rule of the repository's own as a local plugin of that
  file, and ends a refusal with the text of `helpUrl`; all four were tried with the release named, on messages of
  each kind. It reads git, not GitHub, so it checks the commits of a pull request and of a merge group alike,
  between the base the job `check` already knows and the head.

## Decisions

**D-1. The kind is the type in the commit's subject; the note is the commit's body.** The owner's ruling of 23.12,
which rejects a file per change. The subject is Conventional Commits with the scope required:
`<type>(<change>): <sentence>`, so the convention in force, `<change>: <sentence>`, gains the type in front and
loses nothing. The note is the whole body without the trailers: one rule, no key to remember, and the trailers stay
what git says they are.

Not the proposal of the OpenSpec change, though every change has one: a proposal states what a change intends and
reaches `master` before the code, a change reaches `master` by several pull requests, and an archive, a release and
a document have no proposal. What a merge delivered is a fact of the commit that delivered it.

**D-2. The types.** Releasing: `feat` (a capability) → `minor`; `improve` → `patch`; `fix` → `fix`. Conventional
Commits names `feat` and `fix` and maps them to SemVer's MINOR and PATCH; our fourth part takes `fix`, and
`improve`, a type of ours the standard allows, takes `patch`. Releasing nothing: `refactor`, `test`, `docs`, `ci`,
`build`, `chore` of the common convention, and `spec` for an OpenSpec artifact and its archive. A capability is
something new the person who talks to Duq can do, not a row of `docs/capabilities.md`: the connectors took three
rows and are one capability (the owner's ruling of 23.12).

**D-3. The check is commitlint**, a step `Commits` of the job `check`, for a pull request and for a merge group,
over the commits between `BASE` and the head. `commitlint.config.mjs` holds the types, the required scope, and one
rule of our own, as a local plugin: a commit of a releasing type has a body beside its trailers. `helpUrl` holds
the template and names the section of `AGENTS.md`, so the refusal teaches the agent that got it wrong. commitlint
is installed in the CI environment image beside OpenSpec, pinned.

**D-4. Each releasing commit is a release of its own.** After a merge by rebase git knows commits, not pull
requests, so the unit of a release is the commit: one change the person observes is one commit of a releasing
type, and a pull request's other commits are of the types that release nothing. A capability therefore never
shares a release, and `minor` rises by one for each.

**D-5. The pipeline raises by a release pull request**, the model of release-please and changesets, opened by the
project's GitHub App, not by a commit pushed to `master` past the queue: every commit of `master` stays one the
queue checked, and the requirement in force, a merged pull request that changes `VERSION` is released, is the
release, unchanged. `internal/version` does not change: the greeting reads the notes of every version from the
source, where the release pull request writes them.

The job `raise` of a push to `master`, one at a time, in the environment `production`: with no pull request of the
branch `release` open, `.github/ci/raise` takes the first commit of a releasing type after the commit the last
release named, raises the part, writes the two files, and commits `chore(release): <version>` with the trailer
`Released: <that commit>`; the job pushes the branch, opens the pull request and turns its auto-merge on, which
puts it into the queue. The merge is a push to `master`: `release` tags it, and `raise` runs again for the next
commit that waits. The chain needs no timer and no person. A release pull request the queue refuses stays open and
red, and nothing opens another over it.

**D-6. Where a release stopped is told by the release itself.** The release lands after commits merged meanwhile,
so its place in the history does not say what it released; its trailer `Released` does. A commit that writes
`VERSION` by hand, the raise of `major` and `0.3.0.0` itself, has no trailer and releases everything before it.

**D-7. The raise is fifteen lines of shell**, `.github/ci/raise`. No maintained tool computes a version of four
numbers from commits (Research); bump-my-version can raise a part of four, and would bring Python, a package and a
configuration file into a job of two minutes for one addition. The script reads git alone and was tried on a
repository of its own: a fix, a capability and an improvement merged in a row gave `0.3.0.1`, `0.4.0.0` and
`0.4.1.0`, each with its commit's body as the notes, and a releasing commit without a note was refused.

## The GitHub App (created by the owner)

- Name: `duq-release`, owned by the organisation `duq-ecosystem`, installed on the repository `duq` alone; no
  webhook.
- Repository permissions: Contents — read and write; Pull requests — read and write. Nothing else.
- The environment `production` of the repository holds the variable `RELEASE_APP_CLIENT_ID`, the App's client ID,
  and the secret `RELEASE_APP_PRIVATE_KEY`, a private key of the App. The job `raise` makes its token with
  `actions/create-github-app-token`, pinned by its commit.
- The ruleset of `master` stays without a bypass actor: the App merges through the queue like everybody.

## Structure

No package of Go changes. New files: `commitlint.config.mjs`, `.github/ci/raise`. Changed: `.github/workflows/ci.yaml`
(the step `Commits`, the job `raise`), `.github/ci/in-environment` (the head of the range reaches the step),
`build/ci/Dockerfile` (commitlint), `AGENTS.md`, `CONTRIBUTING.md`, `.github/PULL_REQUEST_TEMPLATE.md`.

What changes for a pull request open when this one is merged: its commits are checked in its merge group, so each
is reworded by the template before it is put into the queue.
