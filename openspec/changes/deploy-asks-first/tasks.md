## 1. The deployment asks first

- [x] 1.1 D-4: `readStatuses` takes the stack and the writers; the tests of `Run` stay green
- [x] 1.2 Test `Pipeline: An installation that needs its owner is refused with nothing replaced`, seen failing: no
  error, no status asked
- [x] 1.3 D-2: `install.Unattended`
- [x] 1.4 Test `Pipeline: An installation that needs nobody may be installed without a terminal`
- [x] 1.5 Test `Pipeline: A question that cannot be asked ends with its error`
- [x] 1.6 D-3, D-5: `Deploy` calls it after the pull; the options in `cmd/duq/deploy.go`

## 2. Checks

- [x] 2.1 Build, vet, linter, `go test -short -race -count=1 ./...`, `govulncheck`, the image and
  `go test -race -count=1 -p 1 ./test/integration/... ./test/compose/...`, `openspec validate --all --strict`

## 3. Production

- [x] 3.1 `Pipeline: A deployment that asked the installation first deploys its commit`: the first push after the
  one that deploys this change
- [x] 3.2 `A deployment over a signed-out engine replaces nothing`: run 51367723477 of `b2740023`: refused with that
  line, nothing replaced; run again, deployed
