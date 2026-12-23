Each task of section 1 is one turn of the cycle: the scenario named becomes one test, the test is seen to fail for the
reason expected, then only the code that passes it and every earlier test is written.

## 1. The limit of the tools read

- [x] 1.1 `Pipeline: The tools past the limit are counted and not returned`: the case of the suite of the port
  `Servers` fails to build (the port takes no limit); `Listing`, the limit of `Tools` and `SignIn`, in the servers in
  memory and in the client of `internal/connectors/mcp`
- [x] 1.2 `Pipeline: Tools past the bounds are left out` and `Pipeline: The tools past the limit are counted and not
  named`: the tests fail (the line holds no `<n> more`); `keepTools` keeps the number, `leftOut` writes it, and the
  check of the limit leaves `choose`
- [x] 1.3 `Pipeline: The names of a signed-in server are quoted in the notice`: its test with the bounds of the
  scenario

## 2. Checks

- [x] 2.1 `go build ./...`, `go vet ./...`, the linter, `go test -short -race -count=1 ./...`,
  `openspec validate --all --strict`

## 3. The archive

- [ ] 3.1 Archive the change: `openspec-archive-change`
