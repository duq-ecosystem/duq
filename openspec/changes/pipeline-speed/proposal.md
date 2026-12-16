# Proposal

## Why

A pipeline run of an ordinary push takes about three minutes, and a push that changes `go.sum` more than six: every
run installs Go, restores a large cache, compiles the development tools from source when the cache misses, downloads
the OpenSpec CLI, builds the product image without any cache, and runs the test packages one after another. A push
has to be checked, published and deployed fast, with every check exactly as strict as before: the measured run of the
plain sequential pipeline takes about 80 seconds, and the pipeline itself fails a run that takes more than 120.

## What Changes

- **CI environment image.** `build/ci/Dockerfile` builds `ghcr.io/duq-ecosystem/duq-ci`: the builder image of the
  product `Dockerfile` (the same Go toolchain), the development tools of `tools/*/go.mod` as binaries, the OpenSpec CLI,
  the Docker CLI with Compose, and the module and build caches of this module. Its tag is the hash of its inputs; a run
  resolves the tag to a digest and uses that digest. The run whose inputs are new builds the image and, on a push to
  `master`, pushes it: that run is the slow one.
- **Steps run in the image.** Each check runs in a container of the image with the runner's workspace, temporary
  directory, network and Docker daemon at the same paths, so the tests start containers and the stack exactly as on
  the runner.
- **Product image.** `Dockerfile` takes its builder image as `ARG BUILDER`, defaulting to the pinned `golang` image;
  the pipeline passes the CI environment image, whose caches make the build of the commit take seconds.
- **Tests.** The test packages run in parallel; `internal/agent` shares one Postgres container with a database per
  test; `GORACE=atexit_sleep_ms=0` drops the race detector's one-second pause at every process exit.
- **Deployment.** The deployment is the last step of the one job instead of a second job that waits for a second
  runner; its commands are unchanged. The job takes the environment `production` and the concurrency group of the
  deployments only on a push to `master`.
- **Publication.** The image of the commit and `latest` are pushed by one `docker push --all-tags`.
- **End-to-end programs.** The harness builds both programs of a variant in one `go build`, without version control
  stamping, so that only their links run.

Every check of the pipeline stays: the same linter configuration over the same code, Buf lint, generation and the
"generated code is current" diff and the breaking check against the base commit, `govulncheck ./...`, the build of the
image of the commit, `go test -race -count=1` over all packages, `openspec validate --all --strict`, the secret scan of
the git history, the push of the image and of `latest` on `master`, and the deployment with its refusal check.

What is stored: the CI environment image in the registry, one per set of inputs. No table, column, variable or file
of an installation changes.

Deliberately absent: any check that is skipped, sampled, narrowed or allowed to fail; any cache of test results; a
manual step to update the environment; a self-hosted runner.
