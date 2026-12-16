## Why

The repository is public and is found by people and by search systems that have never seen it. Its page shows no
build status, no picture of how the parts fit, and no forms for a report: a visitor cannot tell in a minute what Duq
is made of or whether it is alive, and an issue arrives without the commit and the engine a bug needs. GitHub's
community standards list a code of conduct and issue and pull request templates as missing.

## What Changes

- `README.md` gets three badges under the title (the pipeline of `master`, the licence, the Go version of `go.mod`)
  and a section `How it works`: one Mermaid diagram of the processes and connections of `docs/architecture.md`, and a
  paragraph that sends the reader to `docs/architecture.md` and `docs/capabilities.md`. Its last paragraph names
  `CODE_OF_CONDUCT.md`.
- `CODE_OF_CONDUCT.md` is added at the root: the project follows the Contributor Covenant 2.1 by reference; a breach
  is reported to a member of the organization or with GitHub's "Report content".
- `.github/ISSUE_TEMPLATE/bug_report.yaml` asks what `CONTRIBUTING.md` asks of a bug: what was done, what was
  expected, what happened, the commit of the installation and its engine.
- `.github/ISSUE_TEMPLATE/capability.yaml` asks what the user should observe and why, as `CONTRIBUTING.md` asks of a
  proposal.
- `.github/ISSUE_TEMPLATE/config.yaml` switches blank issues off and links a question to Discussions and a
  vulnerability to the private advisory form of `SECURITY.md`.
- `.github/PULL_REQUEST_TEMPLATE.md` holds the checklist of the section Pull requests of `CONTRIBUTING.md`.
- `AGENTS.md` maps the new files.

Settings of the repository on GitHub that are not files are changed with this change: topics, a description,
Discussions on, Wiki and Projects off, Dependabot security updates and private vulnerability reporting on.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

None. No requirement names a file this change adds or a line of `README.md` it changes: the install command of
`README.md` stays the one command the capability `install` requires.

## Impact

- Documents: `README.md`, `AGENTS.md`, `CODE_OF_CONDUCT.md`.
- GitHub: `.github/ISSUE_TEMPLATE/`, `.github/PULL_REQUEST_TEMPLATE.md`.
- No code, test, configuration or pipeline file changes. Nothing new is stored. No dependency, process, table or
  mechanism is added.

## Deliberately not changed

- No release and no version tag: `SECURITY.md` states that Duq has no releases and that only the latest commit of
  `master` is supported. Introducing versions is the owner's decision.
- No recording of the installer or of a conversation in `README.md`: it is made from a real installation, not drawn.
- The contact of the code of conduct is the organization's member list, not an address: no file of the repository
  holds personal data.
