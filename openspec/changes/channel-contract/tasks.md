Each task of sections 1 and 2 is one turn of the cycle: the case named becomes one case of the suite, run on the
channel in memory, and is seen to fail on a channel of the test that breaks it. A case the channel in memory and
the adapter pass at once is a regression test of behaviour that works.

## 1. The suite on the channel in memory

- [x] 1.1 `Pipeline: The channel in memory keeps the contract`, the cases of `Receive`: the arrivals with every
  field, the error of `accept`, the ended context; D-1, D-2: `Contract`, `Platform`, the delivery
- [x] 1.2 The cases of `Send`: one message a call, a part outside the text, a refusal for good, a send that did
  not arrive; D-2: the posted messages and the two switches of the channel in memory
- [x] 1.3 The cases of `Drafts`, `Approvals` and `Choices`; D-2: the buttons under a message; D-3
- [x] 1.4 `Pipeline: The channel in memory tells the buttons of what it took` and
  `Pipeline: The cases of an optional port run on the channels that offer it`; D-2, D-3
- [x] 1.5 `Pipeline: A channel that breaks a promise fails the suite` and
  `Pipeline: An arrival that loses a field fails the suite`; D-4
- [x] 1.6 `Pipeline: Working code that imports the channel in memory fails the linter` (`channel-choice`) stays
  green

## 2. The suite on the adapter

- [ ] 2.1 `Pipeline: The registered channel adapters keep the contract`: the platform's side of the Telegram
  package's tests and the one call of the suite; D-5. A case the adapter fails is a defect of the adapter or of the
  channel in memory: stop and report which

## 3. The repository

- [ ] 3.1 `AGENTS.md`: the row of `internal/channel/channeltest` names the contract
- [ ] 3.2 `go build ./...`, the linter, `go test -short -race -count=1 ./...`, `openspec validate --all --strict`
- [ ] 3.3 The description of the pull request gives the lines of test code added and the linter's findings before
  and after; the working code is unchanged
- [ ] 3.4 The checks of the pull request are green, and it is merged by rebase
- [ ] 3.5 Archive the change: `openspec-archive-change`, after `send-outcome` and `core-one-owner`
