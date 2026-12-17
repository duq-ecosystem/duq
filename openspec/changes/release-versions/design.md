# Design

## The version file

`internal/version/VERSION` holds the version followed by one newline, nothing else: `0.0.0.0\n`. The form is the
pattern `^[0-9]+\.[0-9]+\.[0-9]+\.[0-9]+$` applied to the content without its final newline. The meaning of the four
parts is written in `CONTRIBUTING.md`, section `Releases`.

The file is part of the source, so the image `ghcr.io/duq-ecosystem/duq:H` built by the pipeline of the commit `H`
already holds the version of `H`. That resolves the contradiction between a version known to the program and a release
that re-tags a built image: the version is fixed when the commit is made, not when the release is cut, so no rebuild
and no linker flag is needed. The programs read the file through `go:embed` from the package `internal/version`; the
embedding is added by the change `version-greeting`, which is the first to use the version in a program, so that this
change leaves no unused code.

`internal/version/version_test.go` (package `version`) reads `VERSION` with `os.ReadFile` and fails when the content is
not one line ending in a newline whose text matches the pattern. It runs in the step `Tests`, so a malformed version
fails the pipeline before anything is published.

## Job `check`

The step `Publish` of `.github/workflows/ci.yaml` pushes `"$image:$GITHUB_SHA"` only; the line that tags `latest` is
removed and the comment above the step says that the repository receives the tag of the commit. The step `Deploy` and
the command `duq deploy <hash>` it runs on the server are unchanged: production runs the image of the commit hash.

## Job `release`

A second job of `.github/workflows/ci.yaml`, `release`, with:

- `needs: check`;
- `if: github.event_name == 'push' && github.ref == 'refs/heads/master' && github.repository == 'duq-ecosystem/duq'`;
- `runs-on: ubuntu-latest`, `timeout-minutes: 2`;
- `permissions: contents: write` (the tag and the GitHub release) and `packages: write` (the image tags); the job
  `check` keeps `contents: read`, so code under test never holds a token that writes the repository;
- `concurrency: group: release, cancel-in-progress: false`: two pushes in a row never release at once.

Steps:

1. **Checkout**: `actions/checkout`, pinned by the same commit hash as in the job `check`, at `GITHUB_SHA`.
2. **Release**, with `GH_TOKEN` and the registry password set to `GITHUB_TOKEN`:
   - `version=$(cat internal/version/VERSION)`; the image name is `DUQ_IMAGE` of `deploy/.env.example` without its
     tag, as in the step `Publish`;
   - `git ls-remote --exit-code --tags origin "refs/tags/$version"`: status 0 prints `release <version> exists` and
     ends the step with success; status 2 (no such tag) goes on; any other status fails the job;
   - logs in to `ghcr.io` and runs
     `docker buildx imagetools create --tag "$image:$version" --tag "$image:latest" "$image:$GITHUB_SHA"`, which writes
     the existing manifest under the new tags without pulling or building
     (https://docs.docker.com/reference/cli/docker/buildx/imagetools/create/);
   - runs `gh release create "$version" --target "$GITHUB_SHA" --title "$version" --generate-notes --latest`, which
     creates the tag `<version>` on the commit and the release (https://cli.github.com/manual/gh_release_create).

The tag is created last, so a tag exists only for a version whose image tags are written. A job that failed after the
image tags and before the release is re-run with `gh run rerun <run> --job <job>`: `imagetools create` writes the same
tags again. No retry, wait or poll is in the job.

A later push to `master` whose `VERSION` names a released version releases nothing: production still runs it, and its
image keeps only the tag of its commit.

## Install command

`scripts/install.sh` and `DUQ_IMAGE` of `deploy/.env.example` keep `ghcr.io/duq-ecosystem/duq:latest`, which now
names the latest release. The install script is still fetched from `master` by the command of `README.md`; it pulls
the image and runs `duq install` from the image, so the installation is that of the release.

## Documents

- `SECURITY.md`, section `Supported versions`: Duq is released in versions `major.minor.patch.fix`; each release is a
  GitHub release and the image `ghcr.io/duq-ecosystem/duq:<version>`, the latest also `latest`, which the install
  command installs; only the latest release is supported; a fix is made on `master` and reaches users in the next
  release.
- `README.md`, section `Install`: the command installs the latest release.
- `CONTRIBUTING.md`: a section `Releases` with the meaning of the four parts, the file `internal/version/VERSION`, and
  that a pull request which changes it releases the new version when it is merged.
- `AGENTS.md`: the row of `internal/version` names the file `VERSION`, the one place of the version; the row of
  `.github/workflows/ci.yaml` names the job `release`.

## First release

This change writes `0.0.0.0` into `internal/version/VERSION`. The pipeline of the push that merges it releases
`0.0.0.0` on the resulting head `H` of `master`.
