## 1. Sign-in without the token

- [ ] 1.1 Unit test "Pipeline: The output stops reaching the terminal at the token" against `untilToken`, seen failing; the writer (D-1); `onTerminal` uses it

## 2. Unreachable engine

- [ ] 2.1 Unit test "Pipeline: Unavailable is the unreachable engine" over `bufconn`, seen failing; `ErrUnreachable` and the mapping (D-2)

## 3. Closing line

- [ ] 3.1 Unit test "Pipeline: A run that pairs no one closes without the channel's line", seen failing; `pairOwner` and `Run` (D-3); the test of the closing line after a pairing passes

## 4. Release

- [ ] 4.1 `VERSION` `0.0.0.3`, its notes, `docs/capabilities.md` row 32 (D-4)
- [ ] 4.2 Build, lint, all short tests, `openspec validate --all --strict`
- [ ] 4.3 Pull request, `ci` green on its head commit, merged by rebase; the release `0.0.0.3` published

## 5. Production

- [ ] 5.1 `A repeated install command says nothing of Telegram`
- [ ] 5.2 `A stopped runtime's service is named`
- [ ] 5.3 `The sign-in shows no token`
