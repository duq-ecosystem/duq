# Proposal

## Why

The workflow `environment` builds the CI environment image from scratch whenever one of its inputs changes, which
takes six to seven minutes, even when a pull request only adds one Go dependency. In `build/ci/Dockerfile` only the
last stage, `warm`, depends on `go.mod` and `go.sum`: the toolchain, the development tools, the OpenSpec CLI and the
Docker CLI are built by the stages before it and are the same from one build to the next.

## What Changes

- **Registry cache.** The workflow `environment` builds the image with BuildKit's registry cache: it imports the cache
  `ghcr.io/duq-ecosystem/duq-ci-cache` before the build and exports the layers of every stage to it after the build.
  A build reuses every layer whose instruction and inputs are unchanged, so a change of `go.mod` or `go.sum` rebuilds
  only `warm` and the final stage.
- **Pull requests read it.** The step `Environment` of a pull request that builds its own image imports the same
  cache; it exports nothing.
- **Stage order.** Unchanged: `tools` copies only `tools/`, and `warm`, the only stage that copies the whole source,
  is the last stage before the final one.

The tag scheme of the image, its inputs, its content and the steps that use it stay as they are.

What is stored: one cache image, `ghcr.io/duq-ecosystem/duq-ci-cache`, in the project's registry, overwritten by every
build of the workflow `environment`. No table, column, variable or file of an installation changes.

Deliberately absent: a cache per branch or per set of inputs; a cache written by a pull request; the GitHub Actions
cache backend; any change of `build/ci/Dockerfile` beyond its header comment.
