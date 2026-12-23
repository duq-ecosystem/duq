## 1. A switch run again starts the stack

- [x] 1.1 Tests `Pipeline: A switch to the engine of the installation starts the stack alone`, in place of the test
  that wanted nothing run, and `Pipeline: A switch whose stack did not start goes on when it is run again`
- [x] 1.2 D-1: `install.Switch`

## 2. A connector removed while it is used

- [x] 2.1 Tests of the six scenarios of `external-connectors`, seen failing with `no such connector` and
  `the store of secrets failed: no such secret`
- [x] 2.2 D-2, D-3, D-4: `manager.go`, `provider.go`, `vault.go`

## 3. The wait for a renewal

- [x] 3.1 Test `Pipeline: A renewal that waits ends with its request`, seen failing: it waited for the first renewal
- [x] 3.2 D-5: `vault.renewing`

## 4. One step at a time

- [x] 4.1 Test `Pipeline: A step waits for the end of a cancelled one`, seen failing: the engine was given both steps
- [x] 4.2 D-6: `remote.Server`

## 5. Checks

- [x] 5.1 The job `check` of the pull request and of the merge group is green

## 6. Production

- [x] 6.1 Deploy: the job `release` is green, and `GET /health` reports the commit
- [x] 6.2 `A switch to the engine that runs starts nothing anew`
- [ ] 6.3 Archive the change: `openspec-archive-change`
