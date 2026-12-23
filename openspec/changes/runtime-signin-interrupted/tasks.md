## 1. The table of commands

- [x] 1.1 `Pipeline: A command whose program the owner stopped ends as an interrupt`: the test of `forOwner`; D-1
- [x] 1.2 The tests of `cmd/duq` stay green (regression tests)

## 2. Checks

- [x] 2.1 `go build ./... && go vet ./...`, the linter, `go test -short -race -count=1 ./...`,
  `openspec validate --all --strict`

## 3. Production

- [x] 3.1 `An abandoned Claude sign-in keeps nothing` (`engine-claude`), at the CLI's field of the code, on the
  production installation
- [x] 3.1.1 Of 3.1: `Ctrl-C ends the Antigravity sign-in` (`signin-native-screens`) on the production installation:
  seen on production on 23.12

## 4. The archive

- [ ] 4.1 Archive the change: `openspec-archive-change`
