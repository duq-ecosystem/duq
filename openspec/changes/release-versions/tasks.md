## 1. Version

- [x] 1.1 `internal/version/version_test.go`: the test of the form of `VERSION` of `design.md`; it fails while the file
      is missing
- [x] 1.2 `internal/version/VERSION`: `0.0.0.0` and a newline

## 2. Pipeline

- [x] 2.1 `.github/workflows/ci.yaml`, step `Publish`: push the image under the commit hash only; the comment above the
      step says so
- [x] 2.2 `.github/workflows/ci.yaml`: the job `release` of `design.md`, its action pinned by the commit hash of the
      job `check`

## 3. Documents

- [x] 3.1 `SECURITY.md`, section `Supported versions`: releases in versions `major.minor.patch.fix`, only the latest
      release supported
- [x] 3.2 `README.md`, section `Install`: the command installs the latest release
- [x] 3.3 `CONTRIBUTING.md`: section `Releases` with the meaning of the four parts and how a pull request releases a
      version
- [x] 3.4 `AGENTS.md`: the rows of `internal/version` and `.github/workflows/ci.yaml`

## 4. Verification

- [x] 4.1 Every command of the section Commands of `AGENTS.md` passes, `openspec validate --all --strict` included
- [x] 4.2 Before the merge, a commit of this change's branch that writes `0.1.0` into `VERSION` fails the step `Tests`
      of its pull request's pipeline, which runs no job `release`; the commit is then dropped from the branch
- [x] 4.3 After the merge, the pipeline of the head `H` of `master` is green, the job `check` pushes only
      `ghcr.io/duq-ecosystem/duq:H`, and the job `release` releases `0.0.0.0`: `:0.0.0.0` and `:latest` pull without
      credentials with the digest of `:H`, the tag `0.0.0.0` is on `H`, and the GitHub release `0.0.0.0` is the latest
      release
- [x] 4.4 The next push to `master`, `VERSION` unchanged, prints `release 0.0.0.0 exists` and leaves the digest of
      `:latest` on `0.0.0.0`
- [x] 4.5 The install command of `README.md`, run as root on the production server, installs `0.0.0.0`:
      `GET /health` reports `"version":"H"`
