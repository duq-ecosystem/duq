# Design

## D-1. The CI environment image

`build/ci/Dockerfile` builds `ghcr.io/duq-ecosystem/duq-ci` in these stages:

- `dist`: the builder image of the product, passed as `--build-arg GO_IMAGE` and read from `ARG BUILDER` of
  `Dockerfile`, so the Go version and its digest have one source.
- `go`: the pinned slim Debian of the same release with `gcc`, `libc6-dev` (cgo, which the race detector needs),
  `git`, `ca-certificates` and `libstdc++6` (Node), and `/usr/local/go` of `dist`. `GOTOOLCHAIN=local` makes a `go.mod`
  that asks for another Go fail instead of downloading it. The full `golang` image would add half a gigabyte to every
  pull.
- `tools`: `go build` of `buf`, `golangci-lint` and `govulncheck` in `tools/deps` and of `gitleaks` in
  `tools/gitleaks`: the versions are those of `tools/*/go.mod`, the same ones `go tool -modfile=...` runs. Only the
  binaries leave the stage.
- `openspec`: `npm install --global @fission-ai/openspec@2.4.1` in the pinned `node` image; the `node` binary and the
  package leave the stage.
- `warm`: the source of the commit the image is built from, in the directory the pipeline's steps compile in
  (`--build-arg WORKSPACE=$GITHUB_WORKSPACE`, required), because the build cache keys this module's packages by their
  directory. It is compiled the ways the pipeline compiles it: `go mod download`; `go test -race -count=1 -exec
  /bin/true ./...` (every test binary built and vetted, none run); `CGO_ENABLED=0 go build` of both programs (the
  product image); `go build -race` of both programs (the end-to-end tests); `go tool protoc-gen-go` (Buf's plugin);
  `golangci-lint run`. The module cache without its zip files, the build cache and the linter's cache leave the stage.
  A later commit reuses every entry whose inputs it has not changed; the caches are content-addressed, so a stale entry
  is never used.

The final image is the `go` stage with the Docker CLI and its Compose plugin from the pinned `docker` CLI image, the
OpenSpec CLI (`openspec --version` runs at build), the tools, `git config --system safe.directory '*'` (the steps run
as root over a workspace the runner's user owns), and the caches. Every base image is pinned by digest.
`build/ci/Dockerfile.dockerignore` leaves out `.git`, `.env`, the agents' directories, `docs` and `openspec`.

The image is pushed with zstd-compressed layers (`compression=zstd,force-compression=true`, BuildKit `v0.35.2`
pinned by digest in a `docker-container` builder): a pull spends its time decompressing, and zstd decompresses several
times faster than gzip.

## D-2. How a run finds the image

The tag is `hashFiles` of the inputs: `Dockerfile`, `build/ci/Dockerfile`, `build/ci/Dockerfile.dockerignore`, `go.mod`,
`go.sum`, `tools/*/go.mod`, `tools/*/go.sum`. The step `Environment` logs in to the registry and asks it for the tag with
`docker buildx imagetools inspect`:

- found: `docker pull` of the tag; the run exports `CI_IMAGE=ghcr.io/duq-ecosystem/duq-ci@sha256:...` and every later
  step uses that digest.
- `not found`: the step builds the image from the commit; on a push to `master` it pushes it, pulls it and uses its
  digest; on a pull request it loads it into the runner's Docker and uses it there, and pushes nothing. This run is
  the slow one (about six minutes).
- any other error: the step fails.

The digest is not written into the repository: the push that changes an input could not know it before the image
exists, and writing it back would need a second commit. The tag is derived from the commit's own files, so the
environment of a commit is determined by the commit. Only a push to `master` writes a tag, so a pull request cannot
place caches that a later `master` run would use.

The same step pulls the Postgres and NATS images of `compose.yaml` in the background, so the tests do not wait for
them.

## D-3. Steps in the image

`.github/ci/in-environment`, on the `PATH` from the step `Environment`, is the shell of a step that runs in the image
(`shell: in-environment {0}`). It runs `docker run --rm --network host` with the Docker socket, the workspace and
`$RUNNER_TEMP` mounted at their own paths, `TMPDIR=$RUNNER_TEMP`, and `TESTCONTAINERS_HOST_OVERRIDE=localhost`: a path
or a published port a test hands to the Docker daemon means the same inside the container and on the runner, and
Testcontainers reaches published ports on the runner's loopback, where the tests bind them. `GITHUB_SHA`, `BASE` and
`GORACE` are passed through.

## D-4. Job graph and concurrency

One job `check`, then the job `deploy`. A second checking job would cost a runner start and a second pull, and the
image that is published must be the one the tests used and must be pushed only after every check passed, so the checks,
the image and its publication stay in one job.

Inside `check`, in order:

1. Checkout (the whole history: the secret scan and Buf's breaking check need it), `Environment`.
2. `Start the image build and the tests`: a background shell runs, at the same time, `go test -race -count=1 -v` over
   every package but `test/compose`, and the build of the image of the commit (`--build-arg BUILDER=$CI_IMAGE`)
   followed by `go test -race -count=1 -v ./test/compose`, the stack tests that use that image. Output goes to files
   under `$RUNNER_TEMP`; the two exit statuses go into a named pipe made with `mkfifo`. The two `go test` runs together
   cover `./...`.
3. `Message contract` (in a copy of the workspace, since it deletes and regenerates `internal/gen` while the tests read
   the workspace; its commands are unchanged), `Linter`, `Vulnerability scan`, `Specs`, `Secrets`.
4. `Build the image of the commit, and Tests`: reads the named pipe, which blocks until the background shell writes
   the statuses, prints the outputs and fails unless both are 0.
5. On a push to `master`: `Publish the image of the commit and latest`, both pushes at once.

The test packages run in parallel (`go test` without `-p 1`). Their resources do not collide: every container the tests
start has a port the kernel assigned and every Compose project a random name. The package `internal/agent` starts one
Postgres container, on first use, and gives each test a database of its own in it; `TestMain` removes the container.

`GORACE=atexit_sleep_ms=0`, set once at the job and handed by the end-to-end harness to the programs it starts, drops
the race detector's one-second pause at the exit of every race-built process. Every race that happened before the exit
is still reported; only a race in a goroutine still running during that last second would have been missed.

`deploy` reads the head of `master` with `git ls-remote` and needs no checkout; the rest of it is unchanged.

## D-5. Commands of the checks

| Check | Before | Now |
|---|---|---|
| Linter | `go tool -modfile=tools/deps/go.mod golangci-lint run` | `golangci-lint run`, the same version, the same configuration |
| Buf | `go tool -modfile=tools/deps/go.mod buf lint/generate/breaking` | `buf lint/generate/breaking`, same version and arguments; `buf generate` still runs `go tool protoc-gen-go` |
| Vulnerabilities | `go tool -modfile=tools/deps/go.mod govulncheck ./...` | `govulncheck ./...` |
| Tests | `go test -race -count=1 -p 1 -v ./...` | `go test -race -count=1 -v` over `./...` minus `test/compose`, and over `./test/compose` |
| Specs | `npx --yes @fission-ai/openspec@2.4.1 validate --all --strict` | `openspec validate --all --strict`, version 2.4.1 |
| Secrets | `go tool -modfile=tools/gitleaks/go.mod gitleaks git .` | `gitleaks git .` |
| Image | `docker build --build-arg REVISION=$GITHUB_SHA -t <image>:$GITHUB_SHA .` | the same with `--build-arg BUILDER=$CI_IMAGE` |

## D-6. Measurements

Filled from the runs of this change.
