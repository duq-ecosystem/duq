Each task of section 2 is one turn of the cycle: the scenario named becomes one test, the test is seen to fail for
the reason expected, then only the code that passes it and every earlier test is written.

## 1. The measurement

- [x] 1.1 On the production installation, with probe sessions of the Antigravity CLI: the bound and the version of
  the CLI, whether the bound is of a block or of a request, whether a second request of a session is bounded apart.
  The figures are in `design.md`; the probe sessions and their files are removed

## 2. The adapter

- [ ] 2.1 `Pipeline: A prompt at the bound is one request and a byte more makes two`: `requestLimit`, `goesOn` and
  `requests` in `antigravity.go`; `blocks` goes
- [ ] 2.2 `Pipeline: The pieces of a prompt are its text whole`: a row of the same test, with a character of several
  bytes at the cut
- [ ] 2.3 `Pipeline: A prompt above the bound reaches the session as requests in order`: the loop of `Step`
- [ ] 2.4 `Pipeline: A request that only carries the context writes nothing and runs no tool`: `call.carries`,
  `SessionUpdate`, `RequestPermission`
- [ ] 2.5 `Pipeline: A carrying request that fails fails the step`
- [ ] 2.6 The replays of the recordings stay green (regression tests): a prompt within the bound is one request of
  the same blocks

## 3. Checks

- [ ] 3.1 `go build ./...`, `go vet ./...`, the linter, `go test -short -race -count=1 ./...`,
  `openspec validate --all --strict`

## 4. Production and the archive

- [ ] 4.1 Deploy, and verify on the production installation: `The latest message reaches the model in a fresh
  session of a long conversation`
- [ ] 4.2 Archive the change: `openspec-archive-change`
