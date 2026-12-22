Each task of section 1 is one turn of the cycle: the scenario named becomes one test, the test is seen to fail for
the reason expected, then only the code that passes it and every earlier test is written.

## 1. The one bound

- [x] 1.1 `Pipeline: An outcome of the hub past the bound names the bound`: the test of `hub.Client` fails with
  `unexpected EOF`; D-1 and D-2: `connectors.TooLargeError`, `connectors.Bounded`, read by `Await`
- [x] 1.2 `Pipeline: An answer of the registry past the bound fails the request`: the test fails with the text of
  the registry's own; `get` reads through `Bounded`, its block of `http.MaxBytesError` is deleted
- [x] 1.3 `Pipeline: A response past the bound is too large with the bound` and
  `Pipeline: A sign-in names a response past the bound as every method does`: the tests fail with the doubled text;
  `headers.RoundTrip` reads through `Bounded`, `mcp.bounded` notes the error it is given
- [x] 1.4 `Pipeline: A response past the bound fails the call`: the test fails with the text without
  `did not answer: `; D-3: the case of `Manager.call` is deleted
- [x] 1.5 `Pipeline: A body of exactly the bound is read whole` (a regression test)
- [x] 1.6 `ErrTooLarge` is deleted

## 2. Checks

- [x] 2.1 `go build ./...`, `go vet ./...`, the linter, `go test -short -race -count=1 ./...`,
  `openspec validate --all --strict`

## 3. The archive

- [ ] 3.1 Archive the change after `connector-error-kinds` and `tool-result-content`: `openspec-archive-change`
