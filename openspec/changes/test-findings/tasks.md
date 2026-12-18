## 1. Sign-in without the token

- [x] 1.1 Unit test "Pipeline: The output stops reaching the terminal at the token" against `untilToken`, seen failing; the writer (D-1); `onTerminal` uses it
- [x] 1.2 Unit tests "Pipeline: A token broken inside its prefix is read whole" and "Pipeline: A token the CLI clears before it exits is kept", seen failing; the token kept while the CLI runs, the prefix found across rows (D-1)

## 2. Unreachable engine

- [x] 2.1 Unit test "Pipeline: Unavailable is the unreachable engine" over `bufconn`, seen failing; `ErrUnreachable` and the mapping (D-2)

## 3. Closing line

- [x] 3.1 Unit test "Pipeline: A run that pairs no one closes without the channel's line", seen failing; `pairOwner` and `Run` (D-3); the test of the closing line after a pairing passes

## 3a. Runtime's service

- [x] 3a.1 Unit test "Pipeline: The start of an engine without a runtime removes the runtime's service first", seen failing; the step's commands (D-4)

## 4. Release

- [x] 4.1 `VERSION` `0.0.0.3`, its notes, `docs/capabilities.md` row 32 (D-5)
- [x] 4.2 Build, lint, all short tests, `openspec validate --all --strict`
- [ ] 4.3 Pull request, `ci` green on its head commit, merged by rebase; the release `0.0.0.3` published

## 5. Production

- [ ] 5.1 `A repeated install command says nothing of Telegram`
- [ ] 5.2 `A stopped runtime's service is named`
- [ ] 5.3 `The sign-in shows no token`
- [ ] 5.4 `Switching back to an engine without a runtime removes the runtime's service`
