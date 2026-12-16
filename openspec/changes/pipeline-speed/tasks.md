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
- [x] 2.4 The deployment job reads the head of `master` with `git ls-remote`
- [x] 2.5 `AGENTS.md` Commands: the command that builds the CI environment image

## 3. Verification

- [x] 3.1 A push that changes the inputs builds and pushes the image and passes every check
- [ ] 3.2 Two ordinary pushes complete every check and the publication within the time that leaves the deployment
      inside 60 seconds; the per-step times are recorded in `design.md`
- [ ] 3.3 `npx --yes @fission-ai/openspec@2.4.1 validate --all --strict` passes
