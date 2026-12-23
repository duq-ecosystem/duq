Each task of sections 1 to 3 is one turn of the cycle: the scenario named becomes one test, the test is seen to
fail for the reason expected, then only the code that passes it and every earlier test is written.

## 1. The port

- [x] 1.1 `Pipeline: The case of the menu runs on the channels that offer it` and `Pipeline: The channel in
  memory keeps the contract`, with a menu: the tests of `channeltest` fail (no `channel.Menu`, no view `Menu`, no
  `Offered`); D-2: `channel.Command`, `channel.Menu`, the view, `SetMenu`, `Offered`, the case of the contract

## 2. The Telegram adapter

- [x] 2.1 `Pipeline: The bot's commands are set for every chat and every language`: the test fails (the channel
  has no `SetMenu`); D-4: `telegram.Channel.SetMenu`; the platform of the adapter's contract test tells `Offered`
  from the recorded calls, and `Pipeline: The registered channel adapters keep the contract` runs the case of `Menu`
- [x] 2.2 `Pipeline: Commands Telegram refuses are an error of the menu` (passes with 2.1: the error is the
  library's)

## 3. The application

- [x] 3.1 `Pipeline: The start shows the commands of the core in a channel with a menu`: the test fails (the
  channel offers nothing); D-1: `command.Command.Description` and the line of every command; D-3:
  `Agent.showMenu`, called by `Start`
- [x] 3.2 `Pipeline: A menu the platform does not take stops the start`

## 4. Checks

- [x] 4.1 `go build ./... && go vet ./...`, the linter, `go test -short -race -count=1 ./...`,
  `openspec validate --all --strict`
- [x] 4.2 `AGENTS.md`: the row of `internal/command`

## 5. Production and the archive

- [x] 5.1 Deploy, and verify on the production installation: `The bot's menu shows the commands of the core and no
  other`, `The owner reads what a command does beside its name`
- [ ] 5.2 Archive the change: `openspec-archive-change`
