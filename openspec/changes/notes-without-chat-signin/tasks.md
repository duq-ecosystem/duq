## 1. Tests

- [x] 1.1 `internal/version`: a test that fails when a line of the notes of the current version names both a sign-in
      and the chat

## 2. Code

- [x] 2.1 `internal/version/notes/0.0.0.0.md`: the line of the sign-in in the chat removed
- [x] 2.2 `openspec/changes/version-greeting/design.md`: the quote of the notes as the file
- [x] 2.3 `docs/capabilities.md`: the row of `notes-without-chat-signin`

## 3. Checks

- [x] 3.1 Build, lint, all tests, govulncheck, gitleaks, OpenSpec validation
- [x] 3.2 Pull request, merged by rebase when `ci` of its commit is green

## 4. Production

- [ ] 4.1 `The greeting of 0.0.0.0 does not ask for a sign-in in the chat`, with the greeting of `version-greeting`
