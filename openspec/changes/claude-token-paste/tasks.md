## 1. The token's form

- [x] 1.1 Test `Pipeline: The answer's white space is removed and its form checked` red, then `subscriptionToken` and
  its call in `login`
- [x] 1.2 Test `Pipeline: A token pasted as two rows in bracketed paste is kept whole` on the styled field
- [x] 1.3 Test `Pipeline: A token pasted as two rows without bracketed paste is never kept cut` on the styled field
- [x] 1.4 The tokens of the earlier Claude sign-in tests take the form of a subscription token
- [x] 1.5 `AGENTS.md`

## 2. Checks

- [ ] 2.1 Build, vet, linter, unit tests, govulncheck, the image, `test/integration`, `test/compose`,
  `openspec validate --all --strict`; the count of lines before and after

## 3. Production

- [ ] 3.1 Deploy and verify every scenario of the delta that is not `Pipeline:` on the production installation
