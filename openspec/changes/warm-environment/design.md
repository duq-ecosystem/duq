## Context

`build/ci/Dockerfile` ends with the stage `warm`: it copies the repository (without what
`build/ci/Dockerfile.dockerignore` names), compiles every package and test with the race detector, builds the
programs and runs the linter, and the image keeps `/go/pkg/mod` and `/root/.cache`. The workflow `environment` runs
on a push to a branch that changes a listed path, and its step `Build and push` ends at once when the image of the
inputs exists. Go's build cache and the linter's cache are addressed by content, so a cache made from other sources is
never wrong, only less useful. The branch protection of `master` requires the branch to be up to date, so the tree
merged by rebase is the tree of the branch.

## Goals / Non-Goals

**Goals:** a push to `master` compiles and lints nothing that the pull request's branch had at its last push.

**Non-Goals:** a faster pipeline than before; a build on `master`.

## Decisions

### D-1. The workflow `environment` builds at every push to a branch

`.github/workflows/environment.yaml` loses the filter `paths` of its trigger, and the step `Build and push` loses the
early end for an image that exists: it always runs `docker buildx build` with the registry cache as today and pushes
the image under the tag of the inputs. BuildKit decides what is rebuilt: the stages before `warm` are cached unless an
input changed, and `warm` is cached when no file it copies changed, so a push of specs or docs alone builds nothing
anew. The step `Copy the upstream images` is unchanged.

The job `image` is one of the checks of the pull request's head commit, so a pull request merged "with its checks
green" (AGENTS.md) is merged after its image is pushed, and the run of `master` pulls that image.

Rejected: the hash of the sources in the tag — two branches merged one after another would each need an image of the
merged tree, and `master` builds none.
Rejected: keeping the filter with `**.go` added — the packages also embed files of other kinds; the list of what the
image copies has one source, the `.dockerignore`.

## Risks / Trade-offs

- A pull request merged before its job `image` ends → `master` uses the image of an earlier push and is slower by
  that pull request's changes; the two-minute limit still fails a run that is too slow.
- Two branches pushed together → the tag holds the later build; the earlier branch's packages are compiled on
  `master` once more.
- Every push to a branch spends a runner on the workflow; a build of `warm` takes about five minutes.

## Migration Plan

The pull request of this change is itself a push to a branch: its run of `environment` builds the image afresh.
