## REMOVED Requirements

### Requirement: A push to master deploys within two minutes
**Reason**: Replaced by the three-minute CI/CD limit requirement.
**Migration**: Use `A push to master deploys within three minutes`.

### Requirement: CI/CD is one file and ends within two minutes
**Reason**: Replaced by the three-minute CI/CD limit requirement.
**Migration**: Use `CI/CD is one file and ends within three minutes`.

## ADDED Requirements

### Requirement: A push to master deploys within three minutes
The pipeline of a push to `master` SHALL be the job `release`, of plain sequential steps, and the job `analysis`
beside it. The job `release` SHALL be stopped and fail the moment it has run for three minutes, counted from the moment
a runner took it. It SHALL build no image: it publishes and deploys the image the merge group of its commit built.

#### Scenario: Pipeline: a push to master is deployed within three minutes
- **WHEN** the merge queue pushes a commit to `master`
- **THEN** the job `release`, the publication and the deployment included, completes within three minutes of the
  moment a runner took it

### Requirement: CI/CD is one file and ends within three minutes
All of CI/CD SHALL be `.github/workflows/ci.yaml`, with no script or action of this repository beside it. Every job
SHALL be stopped at three minutes and SHALL arm at its start a background deadline from `run_started_at` that kills the
active step at once when the three-minute limit arrives, so any run over 180 seconds from its event, runner wait
included, aborts immediately and fails within 180 seconds. Deployment SHALL require positive remaining time and stop by
180 s.

#### Scenario: Pipeline: a job that exceeds three minutes is stopped
- **WHEN** a run reaches the three-minute limit while a step of any job is still running
- **THEN** the active step is killed at once without waiting for it to finish, and the job and the run fail within 180 seconds

#### Scenario: Pipeline: a push reaches production within three minutes
- **WHEN** a commit is pushed to `master`
- **THEN** the job `release` ends within 180 seconds of the push, and production runs that commit

## MODIFIED Requirements

### Requirement: Nothing is checked twice
Each check SHALL run once for the same files upon the same commit of `master`: a merge group whose files a successful
run of this repository has checked upon the same commit SHALL not be checked again, and any other SHALL be checked in
full. A push to `master` SHALL check nothing. The job `analysis` SHALL fail at once when any other job of the run fails,
and SHALL record the checked files and pass only after every other job of the run has passed within three minutes.

#### Scenario: Pipeline: a merge group of checked files is not checked again
- **WHEN** a pull request whose checks passed is merged and `master` has not moved since
- **THEN** its merge group runs the job `checked` alone

#### Scenario: Pipeline: a merge group of new files is checked
- **WHEN** a pull request whose checks passed is merged after `master` has moved
- **THEN** its merge group runs every check
