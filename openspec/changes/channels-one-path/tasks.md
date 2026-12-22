Each task of sections 1 and 2 is one turn of the cycle: the scenario named becomes one test, the test is seen to
fail for the reason expected, then only the code that passes it and every earlier test is written. A scenario marked
"regression" may pass on its first run.

## 1. The application

- [x] 1.1 `Pipeline: Two channels are one queue`; regression, in `internal/agent`
- [x] 1.2 `Pipeline: A turn of another channel shows its card in the default channel`; regression
- [x] 1.3 `Pipeline: A card is closed in the channel it was shown in`: the test fails (the removal is asked of
  `two`); D-2

## 2. Every added channel

- [x] 2.1 `Pipeline: The core is given every added channel` and
  `Pipeline: A channel without an account of the owner is not run`: the test fails (`two` is not built); D-1,
  with `open.channels` as the adapters by name
- [x] 2.2 `Pipeline: An added channel its platform refuses stops the core`; D-1
- [x] 2.3 `Pipeline: The core runs a channel it was given by the registry alone`; regression after 2.1.
  `Pipeline: The core's composition root names no channel adapter`: the rules `only-channel-telegram` and
  `only-channel-adapter` hold it already, seen by an import added and removed
- [x] 2.4 `Pipeline: The channels of a start follow from the store alone`; regression after 2.1

## 3. The repository

- [x] 3.1 `AGENTS.md`: the rows of `cmd/duq` and `internal/channel/registry`. `docs/capabilities.md`: the row
  `channels-one-path`, `in-progress`
- [x] 3.2 `go build ./...`, the linter, `go test -short -race -count=1 ./...`, `openspec validate --all --strict`
- [ ] 3.3 The description of the pull request gives, for every package of the table of `design.md`, the lines of
  working code and the linter's findings before and after
- [ ] 3.4 The checks of the pull request are green, and it is merged by rebase

## 4. Production

- [ ] 4.1 Deploy: the job `release` is green, and `GET /health` reports the commit
- [ ] 4.2 `The owner talks to Duq as before`
- [ ] 4.3 Archive the change: `openspec-archive-change`
