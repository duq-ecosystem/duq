## 0. Prerequisites

- [x] 0.1 `release-versions` and `channel-setup` are merged; this change is rebased on them and archived after both

## 1. Version and notes in the programs

- [x] 1.1 `internal/version`: tests that `Version` is the text of `VERSION` without its newline; that the pipeline
      fails when `notes/<version>.md` of `VERSION` is missing or blank, or a file of `notes` is not named by a version
      (`Pipeline: A version without notes fails the pipeline`); the table test of `since` of `design.md`, which covers
      `Pipeline: Versions jumped over are told oldest first`, `Pipeline: A journal without a greeted version gets the
      current notes` and `Pipeline: An older version gets its own notes`
- [x] 1.2 The embedding of `VERSION` and `notes`, `Note`, `NotesSince` and `since` of `design.md`
- [x] 1.3 `internal/version/notes/0.0.0.0.md` of `design.md`

## 2. The greeting of a version

- [x] 2.1 Tests of `internal/agent`: every `Pipeline:` scenario of `specs/version-greeting/spec.md` that names an
      agent, and of `specs/install/spec.md`; a test that the notes are asked with the version of the latest
      `input.received` of an origin `version:*`, or with an empty version when the journal holds none; the tests of
      the fixed greeting (`TestUndeliveredGreetingStopsTheStart` and the others that expect `Duq is installed and
      ready. Write to me here.`) are removed
- [x] 2.2 `internal/agent/version.md`, `agent.Version`, `agent.Note`, `state.lastVersion`, the argument of `agent.New`,
      the input of the version in `greet`; the fixed greeting removed and `owner.greeted` read as nothing
- [x] 2.3 `cmd/duq/core.go`: `version.Version` and `version.NotesSince` passed to `agent.New`

## 3. Release and documents

- [x] 3.1 `.github/workflows/ci.yaml`: the step `Release` publishes `--notes-file "internal/version/notes/$version.md"`
      in place of `--generate-notes`
- [x] 3.2 `CONTRIBUTING.md`: the notes of a version and their rules; `AGENTS.md`: the rows of `internal/version` and
      `internal/agent`; `docs/capabilities.md`: the status of `version-greeting`

## 4. Verification

- [x] 4.1 Every command of the section Commands of `AGENTS.md` passes, `openspec validate --all --strict` included
- [x] 4.2 After the merge the pipeline releases `0.0.0.0` with the notes of `internal/version/notes/0.0.0.0.md` and
      deploys it (`Pipeline: the release of 0.0.0.0 shows its notes`)
- [x] 4.3 On the production server the owner receives in Telegram one message written by the model that names
      `0.0.0.0` and tells what its notes say, in the owner's language; the journal holds the turn of the origin
      `version:0.0.0.0`, delivered
- [ ] 4.4 `docker compose restart duq` on the production server: the owner receives nothing more, and the journal
      holds one `input.received` of `version:0.0.0.0`
- [x] 4.5 Cancelled by `signin-terminal`, which removed the sign-in in the chat: a failed greeting: in a temporary
      database of the production Postgres holding a copy of the owner's `users` and `channel_accounts` rows and a stored
      sign-in the runtime no longer accepts, with the core stopped meanwhile, a one-off core run; the owner receives
      `Turn failed: the engine is signed out.` and the sign-in, after `Signed in.` no greeting, and a second run sends
      nothing; the core is started again and the temporary database dropped
- [x] 4.6 A clean installation of the release `0.0.0.0` by the install command of `README.md`, at the next clean
      installation of the production server: after `Signed in.` the owner receives the model's greeting naming
      `0.0.0.0` and telling its notes, and no `Duq is installed and ready. Write to me here.`
