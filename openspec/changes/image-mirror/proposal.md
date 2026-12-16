## Why

Every run of the pipeline of `master` pulled three images from Docker Hub for its tests, and the build of the CI
environment image pulled four more. Docker Hub refuses anonymous pulls of the shared addresses of hosted runners at
times: four runs in a row failed on it. A push must not fail because a registry outside the project refused a pull.

## What Changes

- Every upstream image the repository uses is named as its copy in the project's registry,
  `ghcr.io/duq-ecosystem/mirror/<its name on Docker Hub>:<tag>@<digest of the original>`: the Go image, Debian and
  Node of the builds, Postgres and NATS of the stack, BuildKit of the pipeline.
- The image the test library starts beside its containers is taken from the same place, by the library's own setting
  for a registry prefix.
- The workflow `environment`, which runs on a branch, copies an image the registry lacks from Docker Hub before it
  builds anything. The pipeline of `master` asks Docker Hub for nothing.
- An installation pulls Postgres and NATS from the project's registry too: `compose.yaml` is the single source of
  their names.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `foundation`: where the images of the builds, the stack and the pipeline come from.

## Impact

- `Dockerfile`, `build/ci/Dockerfile`, `deploy/compose.yaml`, `.github/ci/in-environment`,
  `.github/workflows/ci.yaml`, `.github/workflows/environment.yaml`, `AGENTS.md`.
- Stored: nothing in the database. The registry gains the packages `mirror/golang`, `mirror/debian`, `mirror/node`,
  `mirror/postgres`, `mirror/nats`, `mirror/moby/buildkit` and `mirror/testcontainers/ryuk`, public, each an unchanged
  copy of the upstream image.
- Deliberately absent: a list of images beside the files that use them (the names in those files are the list); a
  scheduled refresh (a copy is made when a file names a version the registry lacks); a copy of the distroless base
  image, which comes from `gcr.io`, not from Docker Hub.
- No new dependency. Mechanism: `docker buildx imagetools create`, which copies an image between registries without
  changing its digest.
