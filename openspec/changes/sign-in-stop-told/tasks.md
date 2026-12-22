## 1. The end by the core's stop is told

- [x] 1.1 Test `Pipeline: A sign-in the core's stop ends is given as a notice`, in place of the test that wanted the
  stop silent; seen failing: no notice was given
- [x] 1.2 D-1, D-2: `signInEnd`, `bounded`, `signIn`, `SignIns.end`, `SignIns.forget`
- [x] 1.3 Test `Pipeline: A sign-in the core's stop ends before its link gives no notice`: the behaviour that is kept
- [x] 1.4 D-5: the description of `connectors_connect`

## 2. Checks

- [x] 2.1 Build, vet, linter, `go test -short -race -count=1 ./...`, `govulncheck`, `openspec validate --all --strict`

## 3. Production

- [ ] 3.1 `Duq tells its owner that a restart ended a sign-in`, `Duq gives a good link after the core was killed`
