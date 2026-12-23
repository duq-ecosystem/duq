Each task of section 1 is one turn of the cycle: the scenario named becomes one test, the test is seen to fail for the
reason expected, then only the code that passes it and every earlier test is written.

## 1. The repetition of `getUpdates`

- [x] 1.1 `Pipeline: A failed poll of the pairing is asked again`: the test fails (`Paired` returns the error of the
  call); D-1 in `updates`, the block deleted from `Receive`
- [x] 1.2 `Pipeline: A failed confirmation of the pairing is asked again`: a row of the same test
- [x] 1.3 `Pipeline: A rejected token ends the pairing`: the test fails before 1.1 (the error does not name the
  credential) and passes with it
- [x] 1.4 `Pipeline: A failed poll of the receiving is asked again from the same offset` (a regression test, it passes
  before and after)
- [x] 1.5 The comment of `Paired` loses "A failed call ends it with the error" (D-2)

## 2. Checks

- [x] 2.1 `go build ./...`, `go vet ./...`, the linter, `go test -short -race -count=1 ./...`,
  `openspec validate --all --strict`

## 3. Production and the archive

- [x] 3.1 Deploy, and verify on the production installation: `Polling continues after a server error`: seen on
  production on 23.12: the connection to Telegram cut for 25 s, seven polls failed, `hello` sent meanwhile was
  answered 5 s after its return
- [ ] 3.2 Archive the change: `openspec-archive-change`
