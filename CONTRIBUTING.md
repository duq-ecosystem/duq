# Contributing to Duq

Thank you for your interest. Duq is developed spec-first: every change to what Duq does is written down and approved
before any code exists. This page says how to take part; `AGENTS.md` holds the full rules and applies to people and
coding agents alike.

## Questions and bugs

Open a GitHub issue. For a bug, say what you did, what you expected, what happened instead, the commit of your
installation and the engine it runs on. Remove tokens, keys and personal data from logs before you paste them.

A vulnerability is not reported in an issue: see `SECURITY.md`.

## What gets built

The capabilities of Duq and their order are set by the project owner in `docs/capabilities.md`. To propose a new
capability or a change to an existing one, open an issue first and describe what the user should observe. Do not open
a pull request for a capability that is not on the map.

## How a change is made

1. One change delivers one capability. Its name is the capability's ID from `docs/capabilities.md`.
2. The change is written with OpenSpec under `openspec/changes/<change>/`: `proposal.md` (why, what is stored and
   what is deliberately absent), a spec delta (what the user observes, every requirement with a scenario),
   `tasks.md`, and `design.md` when there is a mechanism to name. It is approved before any code is written.
3. The code implements exactly the approved spec delta and `tasks.md`, test first: a failing test, then the minimum
   code that makes it pass.
4. Specs and code change together. Files under `openspec/specs/` are never edited directly; they change only when a
   change is archived.

## Pull requests

A pull request belongs to one OpenSpec change and contains its artifacts together with the code. Before you open it,
run every command of the section Commands of `AGENTS.md` and make sure each one passes: build, linters, Buf, the
vulnerability and secret scans, all tests and the OpenSpec validation. The pipeline runs the same checks on every
pull request.

## Releases

Duq is released in versions of four parts, `major.minor.patch.fix`; a higher part resets the lower parts to `0`:

- `major` grows only on the project owner's word;
- `minor` grows when a capability of `docs/capabilities.md` is delivered;
- `patch` grows when an existing capability is improved and no capability is added;
- `fix` grows for a release of bug fixes only, including an urgent fix of a broken installation.

The file `internal/version/VERSION` is the one place of the version. A pull request that wants its work released
writes the next version into it; when the pull request is merged and the pipeline of `master` is green, the pipeline
releases that version. Nobody pushes a tag by hand.

The same pull request writes the notes of the version, `internal/version/notes/<version>.md`: a few lines, in English,
each one thing the person who talks to Duq can do now or notices, in that person's words, not what changed in the
code. Duq tells its owner about them when it comes up on the version, and the GitHub release of the version shows
them. A version without its notes fails the pipeline.

## Rules contributors most often trip on

- Everything in the repository is in English: code, comments, specs, documents, commit messages.
- A test of new behaviour is written first and seen to fail for the right reason; a regression test of behaviour that
  already works may pass on its first run. Every scenario of the spec delta is covered by a test.
- No double, fake, stub or mock of a system outside the repository: Telegram, an engine runtime, a model provider,
  systemd, Docker. That behaviour is verified on a real installation.
- No secrets, keys, tokens, personal data, real hostnames or IP addresses in any file or commit message. A value
  comes from an environment variable listed in `deploy/.env.example` with a placeholder.
- Every GitHub Action is pinned by commit hash and every container image by digest.
- No mechanism the change does not name: no timer, retry, cache, fallback or `sleep`.

When the spec does not say what to do, or a change needs a dependency, table or mechanism it does not list, ask in the
issue or the pull request instead of deciding.

## Licence

Duq is licensed under the Apache License 2.0 (`LICENSE`). By submitting a contribution you agree that it is licensed
under the same terms, as section 5 of the licence states.
