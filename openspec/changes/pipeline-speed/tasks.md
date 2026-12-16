## 1. CI environment image

- [x] 1.1 `build/ci/Dockerfile` and `build/ci/Dockerfile.dockerignore`: the toolchain of `ARG BUILDER` of `Dockerfile`
      with `GOTOOLCHAIN=local`, the tools of `tools/*/go.mod` as binaries, the OpenSpec CLI, the Docker CLI with
      Compose, the module and build caches filled from the commit the image is built from
- [x] 1.2 `Dockerfile`: the builder image as `ARG BUILDER`, defaulting to the pinned `golang` image

## 2. Pipeline

- [x] 2.1 Step `Environment`: resolve `ghcr.io/duq-ecosystem/duq-ci:<hash of the inputs>` to a digest; build it when
      the registry has none, push it on a push to `master`; pull the images of the tests
- [x] 2.2 `.github/ci/in-environment`: the shell of a step that runs in the image with the runner's workspace,
      temporary directory, network and Docker daemon at the same paths
- [x] 2.3 Every check runs in the image with its command of before, as plain sequential steps; the test packages run
      in parallel; `internal/agent` shares one Postgres container; `GORACE=atexit_sleep_ms=0`
- [x] 2.4 The deployment reads the head of `master` with `git ls-remote`
- [x] 2.5 `AGENTS.md` Commands: the command that builds the CI environment image
- [x] 2.6 The deployment is the last step of the job `check`, with the environment `production` and the concurrency
      group `deploy-production` on a push to `master` of `duq-ecosystem/duq` only
- [x] 2.7 One step `Publish` tags `latest` and pushes both tags with `docker push --all-tags`
- [x] 2.8 The end-to-end harness builds both programs of a variant in one `go build -race -buildvcs=false`; the
      warm-up builds them the same way
- [x] 2.9 The CI environment image leaves out the toolchain's test suite, the test data of the standard library and of
      the modules, and the tools' symbol tables

## 3. Verification

- [ ] 3.1 A push that changes the inputs builds and pushes the image and passes every check
- [ ] 3.2 A push to `master` is limited to two minutes of its job, runs the step `Duration` and stays within 120 seconds
      from the push; a branch that changes an input builds the image by the workflow `environment`; the
      per-step times are recorded in `design.md`
- [ ] 3.3 `npx --yes @fission-ai/openspec@2.4.1 validate --all --strict` passes
