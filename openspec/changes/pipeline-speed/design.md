# Design

## D-1. The CI environment image

`build/ci/Dockerfile` builds `ghcr.io/duq-ecosystem/duq-ci` in four stages:

- `go`: the builder image of the product, passed as `--build-arg GO_IMAGE` and read from `ARG BUILDER` of
  `Dockerfile`, so the Go version and its digest have one source. `GOTOOLCHAIN=local` makes a `go.mod` that asks for
  another Go fail instead of downloading it.
- `tools`: `go build` of `buf`, `golangci-lint` and `govulncheck` in `tools/deps` and of `gitleaks` in
  `tools/gitleaks`: the versions are those of `tools/*/go.mod`, the same ones `go tool -modfile=...` runs. Only the
  binaries leave the stage.
- `openspec`: `npm install --global @fission-ai/openspec@2.4.1` in the pinned `node` image; the `node` binary and the
  package leave the stage.
- `warm`: the source of the commit the image is built from, compiled the ways the pipeline compiles it: `go mod
  download`; `go test -race -count=1 -exec /bin/true ./...` (every test binary built and vetted, none run);
  `CGO_ENABLED=0 go build` of both programs (the product image); `go build -race` of both programs (the end-to-end
  tests); `go tool protoc-gen-go` (Buf's plugin); `golangci-lint run`. The module cache without its zip files, the build
  cache and the linter's cache leave the stage. A later commit reuses every entry whose inputs it has not changed; the
  caches are content-addressed, so a stale entry is never used.

The final image is the `go` stage with the Docker CLI and its Compose plugin from the pinned `docker` CLI image, the
OpenSpec CLI, the tools, `git config --system safe.directory '*'` (the steps run as root over a workspace the runner's
user owns), and the caches. The base images are pinned by digest. `build/ci/Dockerfile.dockerignore` leaves out `.git`,
`.env`, the agents' directories, `docs` and `openspec`.

## D-2. How a run finds the image

The tag is `hashFiles` of the inputs: `Dockerfile`, `build/ci/Dockerfile`, `build/ci/Dockerfile.dockerignore`, `go.mod`,
`go.sum`, `tools/*/go.mod`, `tools/*/go.sum`. The step `Environment` asks the registry for the tag with
`docker buildx imagetools inspect`:

- found: `docker pull` of the tag; the run exports `CI_IMAGE=ghcr.io/duq-ecosystem/duq-ci@sha256:...` and every later
  step uses that digest.
- `not found`: the step builds the image from the commit, pushes it on a push to `master` (`--push`) and keeps it local
  on a pull request (`--load`), then uses its digest the same way. This run is the slow one.
- any other error: the step fails.

The digest is not written into the repository: the push that changes an input could not know it before the image
exists, and writing it back would need a second commit. The tag is derived from the commit's own files, so the
environment of a commit is determined by the commit.

The same step pulls the Postgres and NATS images of `compose.yaml` in the background, so the tests do not wait for
them.

## D-3. Steps in the image

`.github/ci/in-environment`, on the `PATH` from the step `Environment`, is the shell of a step that runs in the image
(`shell: in-environment {0}`). It runs `docker run --rm --network host` with the Docker socket, the workspace and
`$RUNNER_TEMP` mounted at their own paths, `TMPDIR=$RUNNER_TEMP`, and `TESTCONTAINERS_HOST_OVERRIDE=localhost`: a path
or a published port a test hands to the Docker daemon means the same inside the container and on the runner, and
Testcontainers reaches published ports on the runner's loopback, where the tests bind them. `GITHUB_SHA` and `BASE`
are passed through.

## D-4. Job graph and concurrency

One job `check`, then the job `deploy`. A second job would cost a runner start, and the image that is published must
be the one the tests used and must be pushed only after every check passed, so the checks, the image and its
publication stay in one job.

Inside `check`, in order:

1. Checkout (the whole history: the secret scan and Buf's breaking check need it), log in to the registry,
   `Environment`.
2. `Message contract`: it rewrites `internal/gen`, so it runs before anything reads the source.
3. `Start the image build and the tests`: a background shell builds the image of the commit with
   `--build-arg BUILDER=$CI_IMAGE` and then runs `go test -race -count=1 -v ./...` in the image, writing their output to
   files under `$RUNNER_TEMP` and its exit status into a named pipe made with `mkfifo`.
4. `Linter`, `Vulnerability scan`, `Specs`, `Secrets`, while the background shell runs.
5. `Build the image of the commit, then Tests`: reads the named pipe, which blocks until the background shell writes
   its status, prints both outputs and exits with that status.
6. On a push to `master`: push the image of the commit, then `latest`.

The test packages run in parallel (`go test` without `-p 1`). Their resources do not collide: every container the tests
start has a port the kernel assigned and every Compose project a random name.

`deploy` reads the head of `master` with `git ls-remote` and needs no checkout; the rest of it is unchanged.

## D-5. Commands of the checks

| Check | Before | Now |
|---|---|---|
| Linter | `go tool -modfile=tools/deps/go.mod golangci-lint run` | `golangci-lint run`, the same version, the same configuration |
| Buf | `go tool -modfile=tools/deps/go.mod buf lint/generate/breaking` | `buf lint/generate/breaking`, same version and arguments; `buf generate` still runs `go tool protoc-gen-go` |
| Vulnerabilities | `go tool -modfile=tools/deps/go.mod govulncheck ./...` | `govulncheck ./...` |
| Tests | `go test -race -count=1 -p 1 -v ./...` | `go test -race -count=1 -v ./...` |
| Specs | `npx --yes @fission-ai/openspec@2.4.1 validate --all --strict` | `openspec validate --all --strict`, version 2.4.1 |
| Secrets | `go tool -modfile=tools/gitleaks/go.mod gitleaks git .` | `gitleaks git .` |
| Image | `docker build --build-arg REVISION=$GITHUB_SHA -t <image>:$GITHUB_SHA .` | the same with `--build-arg BUILDER=$CI_IMAGE` |

## D-6. Measurements

Filled from the runs of this change.
