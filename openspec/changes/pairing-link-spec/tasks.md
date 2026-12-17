## 1. Spec

- [x] 1.1 The delta of `owner-identity` states the pairing link as the code draws it: one hyperlink, one hint line, no
      button, the QR code where the rows of the code plus 5 fit
- [x] 1.2 The scenarios of the delta are covered by the existing tests of `internal/install/screen` (`link_test.go`,
      `styled_test.go`); no code or test changes

## 2. Checks

- [ ] 2.1 Build, lint, all tests, govulncheck, gitleaks, OpenSpec validation
- [ ] 2.2 Pull request, merged by rebase when `ci` of its commit is green
