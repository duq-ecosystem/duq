## MODIFIED Requirements

### Requirement: CI/CD is one file and ends within two minutes
All of CI/CD SHALL be `.github/workflows/ci.yaml`, with no script or action of this repository beside it. Every job
SHALL be stopped at two minutes and SHALL arm at its start a background deadline from `run_started_at` that kills the
active step at once when the two-minute limit arrives, so any run over 120 seconds from its event, runner wait included,
aborts immediately and fails within 120 seconds. Deployment SHALL require positive remaining time and stop by 120 s.

#### Scenario: Pipeline: a job that takes longer is stopped
- **WHEN** a run reaches the two-minute limit while a step of any job is still running
- **THEN** the active step is killed at once without waiting for it to finish, and the job and the run fail within 120 seconds

#### Scenario: Pipeline: a push reaches production within two minutes
- **WHEN** a commit is pushed to `master`
- **THEN** the job `release` ends within 120 seconds of the push, and production runs that commit

### Requirement: Nothing is checked twice
Each check SHALL run once for the same files upon the same commit of `master`: a merge group whose files a successful
run of this repository has checked upon the same commit SHALL not be checked again, and any other SHALL be checked in
full. A push to `master` SHALL check nothing. The job `analysis` SHALL fail at once when any other job of the run fails,
and SHALL record the checked files and pass only after every other job of the run has passed within two minutes.

#### Scenario: Pipeline: a merge group of checked files is not checked again
- **WHEN** a pull request whose checks passed is merged and `master` has not moved since
- **THEN** its merge group runs the job `checked` alone

#### Scenario: Pipeline: a merge group of new files is checked
- **WHEN** a pull request whose checks passed is merged after `master` has moved
- **THEN** its merge group runs every check
