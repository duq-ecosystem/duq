# Design

## D-1. The CI environment image

`build/ci/Dockerfile` builds `ghcr.io/duq-ecosystem/duq-ci` in these stages:

- `dist`: the builder image of the product, passed as `--build-arg GO_IMAGE` and read from `ARG BUILDER` of
  `Dockerfile`, so the Go version and its digest have one source. The toolchain's own test suite (`/usr/local/go/test`)
  and the `testdata` directories of the standard library are removed: no step reads them (54 MB).
- `go`: the pinned slim Debian of the same release with `gcc`, `libc6-dev` (cgo, which the race detector needs),
  `git`, `ca-certificates` and `libstdc++6` (Node), and `/usr/local/go` of `dist`. `GOTOOLCHAIN=local` makes a `go.mod`
  that asks for another Go fail instead of downloading it. The full `golang` image would add half a gigabyte to every
  pull.
- `tools`: `go build -ldflags='-s -w'` of `buf`, `golangci-lint` and `govulncheck` in `tools/deps` and of `gitleaks`
  in `tools/gitleaks`: the versions are those of `tools/*/go.mod`, the same ones `go tool -modfile=...` runs. The
  symbol table and debug information, which only a debugger of the tools reads, are left out. Only the binaries leave
  the stage.
- `openspec`: `npm install --global @fission-ai/openspec@2.4.1` in the pinned `node` image; the `node` binary and the
  package leave the stage.
- `warm`: the source of the commit the image is built from, in the directory the pipeline's steps compile in
  (`--build-arg WORKSPACE=$GITHUB_WORKSPACE`, required), because the build cache keys this module's packages by their
  directory. `go mod download`, then the `testdata` directories of the downloaded modules are removed (about 100 MB):
  no build reads them, and since everything below is compiled after the removal, a build that did would fail the
  image build. It is then compiled the ways the pipeline compiles it: `go test -race -count=1 -exec /bin/true ./...`
  (every test binary built and vetted, none run); `CGO_ENABLED=0 go build` of both programs (the product image);
  `go build -race -buildvcs=false` of both programs (the end-to-end tests, D-4); `go tool protoc-gen-go` (Buf's
  plugin); `golangci-lint run`. The module cache without its zip files, the build cache and the linter's cache leave the stage.
  A later commit reuses every entry whose inputs it has not changed; the caches are content-addressed, so a stale entry
  is never used. Every cache file is dated 2100-01-01: the go command (and the linter, which uses the same cache code)
  rewrites the time of an entry it uses when that time is more than an hour old, which in a container copies the whole
  file out of the image layer, and deletes entries more than five days old, which would empty the cache of an image
  that has not changed for five days. A future time triggers neither.

The final image is the `go` stage with the Docker CLI and its Compose plugin from the pinned `docker` CLI image, the
OpenSpec CLI (`openspec --version` runs at build), the tools, `git config --system safe.directory '*'` (the steps run
as root over a workspace the runner's user owns), and the caches. Every base image is pinned by digest.
`build/ci/Dockerfile.dockerignore` leaves out `.git`, `.env`, the agents' directories, `docs` and `openspec`.

The image is pushed with zstd-compressed layers (`compression=zstd,compression-level=22,force-compression=true`, BuildKit `v0.35.2`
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
  the slow one (about five and a half minutes).
- any other error: the step fails.

The digest is not written into the repository: the push that changes an input could not know it before the image
exists, and writing it back would need a second commit. The tag is derived from the commit's own files, so the
environment of a commit is determined by the commit. Only a push to `master` writes a tag, so a pull request cannot
place caches that a later `master` run would use.

## D-3. Steps in the image

`.github/ci/in-environment`, on the `PATH` from the step `Environment`, is the shell of a step that runs in the image
(`shell: in-environment {0}`). It runs `docker run --rm --network host` with the Docker socket, the workspace and
`$RUNNER_TEMP` mounted at their own paths, `TMPDIR=$RUNNER_TEMP`, and `TESTCONTAINERS_HOST_OVERRIDE=localhost`: a path
or a published port a test hands to the Docker daemon means the same inside the container and on the runner, and
Testcontainers reaches published ports on the runner's loopback, where the tests bind them. `GITHUB_SHA`, `BASE` and
`GORACE` are passed through.

## D-4. Job graph

One job `check` of plain sequential steps; nothing runs in the background and no second job waits for a runner:

1. `Checkout` (the whole history: the secret scan and Buf's breaking check need it).
2. `Environment` (D-2).
3. `Message contract`, `Linter`, `Vulnerability scan`, `Specs`, `Secrets`, each in the image.
4. `Build the image of the commit` on the runner, with `--build-arg BUILDER=$CI_IMAGE`.
5. `Tests` in the image: `go test -race -count=1 -v ./...`.
6. On a push to `master`: `Publish`, which tags the image of the commit `latest` and pushes the repository
   `ghcr.io/duq-ecosystem/duq` with `docker push --all-tags`. The runner is a fresh GitHub-hosted machine, so that
   repository has exactly two tags there: the commit hash, from step 4, and `latest`; no test tags or pulls an image of
   it (the CI environment image is the repository `duq-ci`).
7. On a push to `master` of `duq-ecosystem/duq`: `Deploy`, the commands of the former job `deploy` unchanged: it reads
   the head of `master` with `git ls-remote` and ends green with `superseded by a newer push` when the commit is no
   longer the head; it asks the server for `id` with the deployment key and fails unless the key is refused with
   exactly `deploy: not a commit hash`; it runs `deploy/deploy.sh <hash>` over SSH, whose failure fails the run.

The job takes the environment `production`, whose secrets `DEPLOY_*` the step `Deploy` reads and whose branch policy
admits `master` only, and the concurrency group `deploy-production` without cancelling a running job, only on a push to
`master` of `duq-ecosystem/duq`: both are expressions of the event, the ref and the repository, and are empty (no
environment) and the run's own ID (no shared group) on every other run, so a pull request neither needs `production`
nor waits for a deployment. What changes against two jobs: on `master` the whole job, not only the deployment, waits
for a running deployment, and a run still waiting when a newer push arrives is cancelled with all its checks, as the
waiting deployment job was before; the newer run checks a tree that contains its commits. The step `Deploy` runs with
the job's `packages: write`, which it does not use; the job `deploy` had `contents: read` only.

The test packages run in parallel (`go test` without `-p 1`). Their resources do not collide: every container the tests
start has a port the kernel assigned and every Compose project a random name. The package `internal/agent` starts one
Postgres container, on first use, and gives each test a database of its own in it; `TestMain` removes the container.

The end-to-end harness builds the programs from the commit under the race detector, on first use, in two `go build`
commands of both programs each: one links the revision `e2e` in, one links no revision. It builds them with
`-buildvcs=false`, as the product image (whose build context has no `.git`) and the warm-up build them: with version
control stamping the package `main` of each program would be compiled again in every run, because the stamp holds the
commit hash. With it off, every package is a cache hit and only the links, which depend on every package of the
commit, run: measured in the CI environment image, four separate commands took 4.6–5.8 s, the two commands 3.0 s.

`GORACE=atexit_sleep_ms=0`, set once at the job and handed by the end-to-end harness to the programs it starts, drops
the race detector's one-second pause at the exit of every race-built process. Every race that happened before the exit
is still reported; only a race in a goroutine still running during that last second would have been missed.


## D-5. Commands of the checks

| Check | Before | Now |
|---|---|---|
| Linter | `go tool -modfile=tools/deps/go.mod golangci-lint run` | `golangci-lint run`, the same version, the same configuration |
| Buf | `go tool -modfile=tools/deps/go.mod buf lint/generate/breaking` | `buf lint/generate/breaking`, same version and arguments; `buf generate` still runs `go tool protoc-gen-go` |
| Vulnerabilities | `go tool -modfile=tools/deps/go.mod govulncheck ./...` | `govulncheck ./...` |
| Tests | `go test -race -count=1 -p 1 -v ./...` | `go test -race -count=1 -v ./...` with `GORACE=atexit_sleep_ms=0` |
| Specs | `npx --yes @fission-ai/openspec@2.4.1 validate --all --strict` | `openspec validate --all --strict`, version 2.4.1 |
| Secrets | `go tool -modfile=tools/gitleaks/go.mod gitleaks git .` | `gitleaks git .` |
| Image | `docker build --build-arg REVISION=$GITHUB_SHA -t <image>:$GITHUB_SHA .` | the same with `--build-arg BUILDER=$CI_IMAGE` |
| Publication | `docker push <image>:$GITHUB_SHA`, then `docker tag` and `docker push <image>:latest` | `docker tag`, then one `docker push --all-tags <image>` |
| Deployment | a job `deploy` after `check` | the last step of `check`, the same commands |

## D-6. Measurements

The run of `87ce6a3` (two jobs, 79 s from creation to completion): Set up 1, Checkout 2, Environment 14, Message
contract 4, Linter 1, Vulnerability scan 4, Specs 1, Secrets 1, Build the image of the commit 5, Tests 17, Push the image
of the commit 3, Publish 2; then 11 s until a second runner started the job `deploy`, whose step took 10.

- Second runner: the 11 s are gone with the job.
- Publication: one step and one push instead of two; the layers of the second tag were already pushed by the first,
  so the step keeps the cost of one push (about 3 s).
- Tests: in the CI environment image the four separate builds of the end-to-end programs took 4.6–5.8 s; the two
  builds of this design took 3.0–3.5 s, of which the compilation is nothing and the links are everything.
- Environment: the image was 549 MB compressed and 2 159 MB unpacked; without the toolchain's tests, the test data
  and the tools' symbol tables it is 454 MB and 1 982 MB (tools 84 → 43 MB compressed, module cache 68 → 22, Go 57 →
  49). The rest is used: the build cache (166 MB compressed, 839 MB unpacked) holds what the tests, the linter, the
  end-to-end programs and the product image compile; the module cache their sources; `gcc` and `libc6-dev` the race
  detector's cgo, and `git` (with the Perl it depends on) the secret scan, Buf's breaking check and the go command;
  `node` the OpenSpec CLI. The pull is the transfer of the compressed layers and their unpacking on the runner's disk.
- Message contract: Buf itself takes 0.6 s on the runner (traced in the run of `8ed0802`) and 0.4 s locally; the other
  3.3 s pass between the start of the step and the first command of its script, the start of the first container of
  the image on the runner, which a second container does not pay (the next step, Linter, takes 1 s in all). The first
  step that runs in the image pays it, whichever it is.
- Deployment (10 s): the SSH connection that checks the refusal (2 s with `git ls-remote`), the SSH connection of the
  deployment and its `git fetch` (2 s), the start of the installer and the resolution of the image (1 s), the pull of
  the changed layers of the product image (2.4 s), the installer's sign-in question in a container (0.4 s),
  `docker compose up -d --wait` until the new core reports healthy (2 s), the node's installation (0.5 s). Each is a
  command of the installation that every installer run executes (`install.sh` is deployed exactly as a user runs it)
  or the refusal check; none repeats another.
