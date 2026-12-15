# Tasks

Each task is done test-first: the failing test of every scenario it names, seen failing for the right reason, then
the minimum code. Scenario names refer to the spec delta of this change.

## 1. Command

- [ ] 1.1 "New conversation does not see the earlier messages", "New conversation waits for the running turn", "New
  conversation starts while the node is away", "Text that only begins with the command goes to the model" (D-1).

## 2. Menu

- [ ] 2.1 The double's `setMyCommands` (D-3); "Core registers its command", "Command registration is repeated after a
  Telegram error" (D-2).

## 3. Documents and production

- [ ] 3.1 Documents of D-5.
- [ ] 3.2 Push; the pipeline is green; on production `/new` answers `New conversation started.` and the next answer
  shows no knowledge of the message before it.
