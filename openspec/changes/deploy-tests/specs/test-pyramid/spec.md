## ADDED Requirements

### Requirement: The deployment has no test

No test of this repository SHALL run `duq deploy`. The deployment SHALL be verified by the pipeline run that deploys a
green push to `master`.

#### Scenario: Pipeline: A green push is deployed with no test of the deployment

- **WHEN** a commit is pushed to `master` and its checks pass
- **THEN** no test of the run ran `duq deploy`, and the run's deployment step is green
