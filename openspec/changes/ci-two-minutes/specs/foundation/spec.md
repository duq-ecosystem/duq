## ADDED Requirements

### Requirement: CI/CD is one file and ends within two minutes
All of CI/CD SHALL be `.github/workflows/ci.yaml`, with no script or action of this repository beside it. Every job
SHALL be stopped at two minutes. A run that has taken more than 120 seconds from the event that created it, the wait
for a runner included, SHALL fail, and the deployment of a push to `master` SHALL be stopped at 120 seconds from the
push.

#### Scenario: Pipeline: a job that takes longer is stopped
- **WHEN** a job of a run has run for two minutes
- **THEN** it is stopped and the run fails

#### Scenario: Pipeline: a push reaches production within two minutes
- **WHEN** a commit is pushed to `master`
- **THEN** the job `release` ends within 120 seconds of the push, and production runs that commit

### Requirement: Nothing is checked twice
Each check SHALL run once for the same files upon the same commit of `master`: a merge group whose files a run of this
repository has checked upon the same commit SHALL not be checked again, and any other SHALL be checked in full. A push
to `master` SHALL check nothing. The job `analysis` SHALL pass only when every other check passed.

#### Scenario: Pipeline: a merge group of checked files is not checked again
- **WHEN** a pull request whose checks passed is merged and `master` has not moved since
- **THEN** its merge group runs the job `checked` alone

#### Scenario: Pipeline: a merge group of new files is checked
- **WHEN** a pull request whose checks passed is merged after `master` has moved
- **THEN** its merge group runs every check

## REMOVED Requirements

### Requirement: The pipeline runs in a prepared environment
**Reason**: Building the image took longer than the limit.
**Migration**: The checks run on the runner, with the toolchain of `go.mod` and the tools of `tools/*/go.mod`.

### Requirement: The CI environment image is named by its inputs
**Reason**: There is no such image.
**Migration**: None.

### Requirement: A branch builds the CI environment image
**Reason**: There is no such image.
**Migration**: None.
