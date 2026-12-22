## 1. Code

- [x] 1.1 `process.Start` reads standard error by `bufio.Reader`; `lines` is gone
- [x] 1.2 The agent file by `fmt.Sprintf`; the test compares the whole file, green before and after
- [x] 1.3 `step`, `kill`, `outcome`, `handleToolCall`, `fromUsage` folded into their one caller
- [x] 1.4 `SignedIn` of `native` and `antigravity`; `native.listTools`
- [x] 1.5 `CredentialsContract` as one sequence; the table of `Contract` without `usage` and `watched`
- [x] 1.6 Build, linter, unit tests, the integration tests of `process.Start`, `govulncheck`, `openspec validate`

## 2. Pipeline

- [ ] 2.1 `Pipeline: The agent file of the Antigravity CLI is written whole as before`
- [ ] 2.2 `Pipeline: A runtime's standard error is logged by lines as before`
- [ ] 2.3 `Pipeline: Every keeper of a sign-in passes the one sequence`
