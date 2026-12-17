## 1. Version in the programs

- [ ] 1.1 `internal/version`: test that `Version` is the text of `VERSION` without its newline; then the embedding of
      `design.md`

## 2. Default channel

- [ ] 2.1 Tests of `internal/identity/postgres`: the first pairing makes its channel the default; a pairing in another
      channel keeps it; `Resolve` returns it
- [ ] 2.2 `internal/migrations/0005_default_channel.sql`, `identity.User.DefaultChannel`, and the queries of
      `design.md`

## 3. The greeting of a version

- [ ] 3.1 Tests of `internal/agent`: every `Pipeline:` scenario of `specs/version-greeting/spec.md` and
      `specs/install/spec.md`; the tests of the fixed greeting (`TestUndeliveredGreetingStopsTheStart` and the others
      that expect `Duq is installed and ready. Write to me here.`) are removed
- [ ] 3.2 `internal/agent/version.md`, the version argument of `agent.New`, the input of the version in `Start`; the
      fixed greeting removed and `owner.greeted` read as nothing
- [ ] 3.3 `cmd/duq/core.go`: `version.Version` passed to `agent.New`

## 4. Version and documents

- [ ] 4.1 `internal/version/VERSION`: `0.1.0.0`
- [ ] 4.2 `AGENTS.md`: the rows of `internal/version`, `internal/identity` and `internal/agent`; `docs/capabilities.md`:
      the status of `version-greeting`

## 5. Verification

- [ ] 5.1 Every command of the section Commands of `AGENTS.md` passes, `openspec validate --all --strict` included
- [ ] 5.2 After the merge the pipeline releases `0.1.0.0` and deploys it; on the production server the owner's row of
      `users` has `default_channel = 'telegram'`
- [ ] 5.3 On the production server the owner receives in Telegram one message written by the model that names
      `0.1.0.0`, and the journal holds the turn of the origin `version:0.1.0.0`, delivered
- [ ] 5.4 `docker compose restart duq` on the production server: the owner receives nothing more, and the journal
      holds one `input.received` of `version:0.1.0.0`
- [ ] 5.5 A signed-out engine: in a temporary database of the production Postgres holding a copy of the owner's
      `users` and `channel_accounts` rows, with the core stopped meanwhile, a one-off core run with an engine without
      a sign-in; the owner receives `Turn failed: the engine is signed out; run the install command on the server
      again.` and nothing else, a second run sends nothing; the core is started again and the temporary database
      dropped
- [ ] 5.6 A clean installation of the release `0.1.0.0` by the install command of `README.md`, at the next clean
      installation of the production server: the owner receives the model's greeting naming `0.1.0.0`, and no
      `Duq is installed and ready. Write to me here.`
