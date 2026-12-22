Each task of section 1 is one turn of the cycle: the scenario named becomes one test, the test is seen to fail for the
reason expected, then only the code that passes it and every earlier test is written.

## 1. The one lookup

- [x] 1.1 `Pipeline: The lookup of an unknown channel names the channels there are`:
  `TestTheLookupOfAnUnknownChannelNamesTheChannelsThereAre` of `internal/channel/adapter` fails (no `Named`); D-1:
  `adapter.Named`
- [x] 1.2 `Pipeline: A channel nobody registered cannot pair`, `Pipeline: The core refuses an unknown default
  channel` and `Pipeline: An unknown default channel stops the core`:
  `TestTheCoreAndThePairingRefuseAnUnknownDefaultChannel` takes the one text; `registry.Get` calls `adapter.Named`
- [x] 1.3 Refactor with the tests green: `install.channelInstall` asks `adapter.Named`

## 2. Checks

- [x] 2.1 `go build ./...`, `go vet ./...`, the linter, `go test -short -race -count=1 ./...`,
  `openspec validate --all --strict`

## 3. The archive

- [ ] 3.1 Archive the change: `openspec-archive-change`
