## 1. Claude

- [x] 1.1 Unit test `TestTheTerminalsLateReplyReachesTheNextReader` (D-3); it times out before the change
- [x] 1.2 `onTerminal` reads the owner's terminal through `cancelreader`, cancels and waits for the copy when the CLI's
      output ends (D-2); `github.com/muesli/cancelreader` a direct dependency

## 2. Documents

- [x] 2.1 `docs/capabilities.md` row `signin-terminal-handback`

## 3. Checks

- [x] 3.1 Build, lint, Buf, image, all tests, govulncheck, gitleaks, OpenSpec validation
- [ ] 3.2 Pull request, merged by rebase when `ci` of its commit is green

## 4. Production (by the owner)

- [ ] 4.1 `The prompt after a Claude sign-in holds no terminal reply`, at the next sign-in of the engine `claude`
