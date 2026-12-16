## Context

The pipeline of `master` must not depend on Docker Hub. The images are pinned by digest already, so a copy is
verifiable: the same digest is the same content.

## Decisions

### D-1 The name of a copy holds the name of the original

A copy is `ghcr.io/duq-ecosystem/mirror/<name on Docker Hub>:<tag>@sha256:<digest>`. The upstream reference is the
copy's name without the prefix, on `docker.io`. So the files that use an image are the only list of images, and no
second file can disagree with them.

### D-2 The copies are made by the workflow `environment`

Its first step, `Copy the upstream images`, collects every reference with the prefix and a digest from `Dockerfile`,
`build/ci/Dockerfile`, `deploy/compose.yaml` and the workflows, adds the image of the test library, and for each one
the registry does not have runs `docker buildx imagetools create --tag <copy without the digest> docker.io/<name>`,
then inspects the copy by its digest: a copy whose digest differs is not found and fails the step. The workflow is
triggered by a push to a branch that changes one of those files, `go.mod` or `go.sum`. The step runs before BuildKit is
started, because BuildKit itself is one of the copies.

### D-3 The image of the test library

testcontainers-go starts `testcontainers/ryuk` beside its containers, with the tag of the library's constant
`ReaperDefaultImage`. The workflow reads that constant from the module the repository pins and copies that image; the
shell of the pipeline's steps sets `TESTCONTAINERS_HUB_IMAGE_NAME_PREFIX=ghcr.io/duq-ecosystem/mirror`, the library's
setting that takes a Docker Hub image from another registry. The tag has one source, the library.

### D-4 The copies are public

An installation and a developer pull them without signing in, and so does a test in the pipeline.

## Risks / Trade-offs

- The first copy of a new version still asks Docker Hub, on a branch. A refusal there fails the branch's workflow,
  which is run again; `master` is not affected.
- The project distributes unchanged copies of upstream images. Their licences allow it.
