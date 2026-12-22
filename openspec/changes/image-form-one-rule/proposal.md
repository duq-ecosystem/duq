## Why

`DUQ_IMAGE` is `<repository>:<tag>`, and the image of a commit is that repository under the commit's hash. The rule
was written by hand four times, each differently:

- `install.Deploy` cut the last element of the path at its first colon;
- the job `check` of the pipeline cut the value of `.env.example` at its last colon (`${image%:*}`);
- the job `release` did the same in a second copy;
- `builtImage` of `test/compose` cut at the last colon by `strings.LastIndex`.

The copies disagree. For an image pinned by a digest, `registry.example/owner/duq@sha256:<digest>`, the deployment
took `duq@sha256` for the repository, asked Docker for `registry.example/owner/duq@sha256:<hash>` and failed with
Docker's words, although its own rule is to refuse a `DUQ_IMAGE` that does not end in `:<tag>`. The loop variable
`path` of `Deploy` shadowed the package `path` the cut used.

## What Changes

- The form of `DUQ_IMAGE` is decided by one function, `install.CommitImage(image, hash)`: the image of the commit in
  the repository `image` names. It reads the reference by `github.com/distribution/reference`, the grammar Docker
  itself reads an image by, and refuses an image that is not a repository and a tag and nothing more: one without a
  tag, and one with a digest, with or without a tag.
- `duq deploy` over a `DUQ_IMAGE` pinned by a digest fails with
  `DUQ_IMAGE: does not end in :<tag>: "<value>"` before it pulls anything.
- `install.Deploy` and `builtImage` of `test/compose` call the function; their cuts are deleted, and with them the
  import of `path` in `deploy.go`.
- The pipeline reads the repository of the product image in one place, the script `.github/ci/product`, which the
  jobs `check` and `release` both call; the two copies of the cut in `ci.yaml` are deleted. The two jobs run in
  different runs (a merge group, a push), so a file of the repository is the one thing they share.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `foundation`: what a deployment does with a `DUQ_IMAGE` that is not a repository and a tag; where the pipeline
  reads the repository of the product image.

## Impact

Code: `internal/install/deploy.go` (`CommitImage`, its call in `Deploy`), `test/compose/install_test.go`
(`builtImage` calls it), `.github/ci/product` (new), `.github/workflows/ci.yaml` (two calls of it), `.golangci.yaml`
(the import allowed to `internal/install`), `AGENTS.md` (the row of the script).

Stored: nothing.

Dependencies: `github.com/distribution/reference` v0.6.0 becomes a direct dependency. It is already in the module
graph as an indirect one, at this version; no module is downloaded that was not, and `go.sum` does not change.

Deliberately absent:

- No normalisation of the image: `duq:1` stays `duq:<hash>`, not `docker.io/library/duq:<hash>`; the function uses
  `reference.Parse`, not `ParseNormalizedNamed`.
- No check of `DUQ_IMAGE` by the installer: `duq install` hands the value to Docker as it is, and an image pinned by
  a digest may still be installed. Only a deployment, which replaces the tag, needs a tag.
- No command of `duq` that prints the repository for the pipeline: the job `release` has two minutes and no Go
  toolchain, so the pipeline's one place is a shell script of two lines.
- No test of the script and none of `duq deploy`: the script is verified by the pipeline run that builds and
  publishes the image by its output.
