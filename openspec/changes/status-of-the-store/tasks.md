Each task of sections 1 to 3 is one turn of the cycle: the scenario named becomes one test, the test is seen to fail
for the reason expected, then only the code that passes it and every earlier test is written.

## 1. The credential

- [x] 1.1 `Pipeline: The status of a kept credential asks no platform`: the test fails, the platform is asked and
  the status is 3; D-2: `credentialKept`
- [x] 1.2 `Pipeline: A kept credential the platform refuses is asked again` and `Pipeline: The core and the status
  read the channel's credential by one function` under `--accepted` (the behaviour `--status` had)

## 2. The sign-in

- [x] 2.1 `Pipeline: The status of a kept sign-in asks no provider`: the test fails with the error of the request to
  the provider; D-2, D-3: `signInKept`
- [x] 2.2 `Pipeline: An engine that keeps no sign-in has no status`: the test fails, the runtime is started; and
  `Pipeline: The sign-in of a runtime names the variable of a missing executable` under `--accepted`

## 3. The installer and the deployment

- [x] 3.1 D-6: `Stack.Status` takes the flag; the tests stay green
- [x] 3.2 `Pipeline: On a terminal the installer asks the platform and the engine` and `Pipeline: Without a terminal
  the installer reads what Duq keeps`: the test fails, `--status` is asked on a terminal; D-4
- [x] 3.3 `Pipeline: A kept credential the platform refuses is asked again on a terminal`; D-5
- [x] 3.4 `Pipeline: An engine that keeps no sign-in is signed in on a terminal only`: the test fails, the status is
  asked and the sign-in run without a terminal; D-4
- [x] 3.5 `Pipeline: A run without a terminal does not ask an engine that keeps no sign-in` and the refusal of D-7:
  the tests fail on the third status and on the text
- [x] 3.6 D-8: `unattended` and `export_test.go`

## 4. Checks

- [x] 4.1 `go build ./...`, `go vet ./...`, the linter, `go test -short -race -count=1 ./...`,
  `openspec validate --all --strict`

## 5. Production and the archive

- [x] 5.1 `Pipeline: A deployment that asked the installation first deploys its commit`: the first push after the
  one that deploys this change
- [x] 5.2 `An upgrade on a terminal over an accepted credential asks nothing`
- [x] 5.3 `Engine with a revoked key is signed out`: not run with a key the provider revoked; closed by
  `Pipeline: A kept key the provider refuses is kept and not accepted` and the owner's word of 23.12 that the checks are over
- [x] 5.4 Archive the change: `openspec-archive-change`
