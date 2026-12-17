# Design

## Version and tag

A version matches the GitHub Actions filter pattern `[0-9]+.[0-9]+.[0-9]+.[0-9]+`: `[0-9]` matches one digit and `+`
one or more of the preceding character
(https://docs.github.com/en/actions/reference/workflows-and-actions/workflow-syntax#filter-pattern-cheat-sheet). The
tag is the version itself, `0.0.0.0`, annotated (`git tag -a <version> -m <version>`). A tag of any other name runs
nothing. The meaning of the four parts is written in `CONTRIBUTING.md`, section `Releases`, with the release commands.

## Workflow `release`

`.github/workflows/release.yaml`, triggered by `on: push: tags: ['[0-9]+.[0-9]+.[0-9]+.[0-9]+']`. One job,
`release`, on `ubuntu-latest`, with `permissions: contents: write` (the GitHub release) and `packages: write` (the
image tags), shell `bash`. Steps:

1. **Checkout**: `actions/checkout`, pinned by the same commit hash as in `ci.yaml`, checks out the tag; `HEAD` is the
   tagged commit.
2. **Image**: reads the image name from `DUQ_IMAGE` of `deploy/.env.example` and drops its tag, as the step `Publish`
   of `ci.yaml` does; logs in to `ghcr.io` with `GITHUB_TOKEN`; runs
   `docker buildx imagetools create --tag "$image:$GITHUB_REF_NAME" --tag "$image:latest" "$image:$(git rev-parse HEAD)"`.
   `imagetools create` writes the existing manifest under the new tags in the registry, without pulling or building
   (https://docs.docker.com/reference/cli/docker/buildx/imagetools/create/). When the registry has no image of the
   commit, because the commit is not on `master`, its pipeline failed or has not published yet, the command fails and
   so does the run; nothing is tagged and no GitHub release is created.
3. **GitHub release**: `gh release create "$GITHUB_REF_NAME" --verify-tag --title "$GITHUB_REF_NAME"
   --generate-notes --latest`, with `GH_TOKEN` set to `GITHUB_TOKEN`
   (https://cli.github.com/manual/gh_release_create). `--verify-tag` refuses to create the tag on the server;
   `--generate-notes` writes the notes GitHub generates from the pull requests merged since the previous release.

The tool versions are those of the runner image (`docker buildx`, `gh`); the workflow adds no action besides
`actions/checkout`.

A run that failed because the pipeline of the commit had not published yet is re-run with `gh run rerun <run>` once
it has. No retry, wait or poll is in the workflow.

## Pipeline of `master`

The step `Publish` of `ci.yaml` pushes `"$image:$GITHUB_SHA"` only; the line that tags `latest` is removed and the
comment above the step says that the repository receives the tag of the commit. The step `Deploy` and
`deploy/deploy.sh` are unchanged: production runs the image of the commit hash.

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
- `CONTRIBUTING.md`: a section `Releases` with the meaning of the four parts and the two commands that cut a release.
- `AGENTS.md`: a row of `.github/workflows/release.yaml` in the repository table, and the release commands in
  `Commands`.

## First release

After the pull request of this change is merged and the pipeline of the resulting head `H` of `master` is green, a
maintainer runs `git tag -a 0.0.0.0 -m 0.0.0.0 H` and `git push origin 0.0.0.0`.
