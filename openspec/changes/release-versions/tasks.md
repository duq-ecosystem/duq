## 1. Pipeline

- [ ] 1.1 `.github/workflows/ci.yaml`, step `Publish`: push the image under the commit hash only; the comment above the
      step says so
- [ ] 1.2 `.github/workflows/release.yaml`: the workflow `release` of `design.md`, its action pinned by commit hash

## 2. Documents

- [ ] 2.1 `SECURITY.md`, section `Supported versions`: releases in versions `major.minor.patch.fix`, only the latest
      release supported
- [ ] 2.2 `README.md`, section `Install`: the command installs the latest release
- [ ] 2.3 `CONTRIBUTING.md`: section `Releases` with the meaning of the four parts and the commands that cut a release
- [ ] 2.4 `AGENTS.md`: the row of `.github/workflows/release.yaml` and the release commands

## 3. Verification

- [ ] 3.1 Every command of the section Commands of `AGENTS.md` passes, `openspec validate --all --strict` included
- [ ] 3.2 After the merge, the pipeline of the head `H` of `master` is green and pushes only `ghcr.io/duq-ecosystem/duq:H`
- [ ] 3.3 Cut `0.0.0.0` on `H`: `git tag -a 0.0.0.0 -m 0.0.0.0 H` and `git push origin 0.0.0.0`; the run of the
      workflow `release` is green, `:0.0.0.0` and `:latest` pull without credentials with the digest of `:H`, and the
      GitHub release `0.0.0.0` is the latest release
- [ ] 3.4 A version tag pushed on a commit of this change's branch, before the merge, fails the workflow `release`
      with no image tag and no GitHub release; the tag is then deleted from the repository
- [ ] 3.5 The next push to `master` leaves the digest of `:latest` on `0.0.0.0`
- [ ] 3.6 The install command of `README.md`, run as root on the production server, installs `0.0.0.0`:
      `GET /health` reports `"version":"H"`
