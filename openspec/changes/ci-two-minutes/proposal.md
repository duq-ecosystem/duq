## Why

The owner's rule is that CI/CD takes at most two minutes and fails when it takes more. The job `check` had a limit of
thirty minutes, `analysis` of ten, the workflow `environment` none, and the way from a push to production was bounded
job by job. A release took seven minutes: a pull request was checked, its merge group checked the same files again,
and the environment image was built for five and a half minutes at every push.

## What Changes

- All of CI/CD is `.github/workflows/ci.yaml`: `environment.yaml`, `.github/actions/`, `.github/ci/` and `build/ci/`
  are removed. The checks run on the runner; the Go toolchain is the one of `go.mod`, the tools are those of
  `tools/*/go.mod`, and the compiled files are kept by `actions/cache`.
- Every check stays. They run side by side, and each once: a merge group of files already checked upon the same commit
  of `master` is not checked again.
- Every job is stopped at two minutes; a run that takes longer from its event fails; the deployment is stopped at two
  minutes from the push.

## Capabilities

### Modified Capabilities

- `foundation`: the limit of the pipeline, and the environment its checks run in.

## Impact

`.github/`, `build/ci/`, `sonar-project.properties`, `Dockerfile`, `AGENTS.md`. Nothing is stored. The changes
`pipeline-trust`, `pipeline-one-check` and `master-writes-what-master-uses` modify the requirements this one removes:
it is archived after them.

A version of Go or of a tool that nothing has compiled yet compiles from nothing in its pull request and can be stopped
by the limit; running it again goes on from what the stopped run kept only on `master`.
