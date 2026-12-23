Each task of sections 1 and 2 is one turn of the cycle: the test is seen to fail for the reason expected, then only the
code that passes it and every earlier test is written. The decision named is the one of `design.md`.

## 1. The search

- [x] 1.1 Tests `Pipeline: The search tells the shipped servers first and the registry's after` and
  `Pipeline: A registry entry without a title is told by its name`, seen failing: the registry's line ended without
  the mark
- [x] 1.2 D-1, D-2, D-3: `unchecked`, `catalogue.checked`, the marks of `serverLine`

## 2. The card of a connection

- [x] 2.1 Tests `Pipeline: The card of a connection is the resolved server`,
  `Pipeline: The card of a kept server that is not shipped carries the mark` and the test of an address, seen
  failing: the card had no last line; `Pipeline: The card of a shipped server carries no mark` passes before and
  after
- [x] 2.2 D-4: the last line of `connectCard`

## 3. Checks

- [x] 3.1 Build, vet, linter, `go test -short -race -count=1 ./...`, `openspec validate --all --strict`; the count of
  working lines before and after, for the pull request

## 4. Production

- [x] 4.1 `The owner sees in a search which servers are not checked`: `/connect notion` in Telegram
- [x] 4.2 `The owner sees on the card that a server is not checked`: the owner asks Duq to connect a server by an
  address, then a shipped one, and reads the two cards
- [ ] 4.3 Archive the change: `openspec-archive-change`, after `tools-live-in-memory`
