## ADDED Requirements

### Requirement: A pull request reaches master through a merge queue

A pull request SHALL reach `master` only through the merge queue of the repository, merged by rebase once the check
`check` passes on its merge group. The job `check` of a pull request SHALL fail unless the check
`SonarCloud Code Analysis` of the pull request's head commit succeeded.

#### Scenario: Pipeline: A pull request reaches master through the queue

- **WHEN** a pull request whose checks passed is added to the merge queue while `master` has moved since its branch
  was cut
- **THEN** it is merged into `master` by rebase without its branch being updated by hand, after `check` passed on
  its merge group

#### Scenario: Pipeline: A pull request the analysis fails does not reach the queue

- **WHEN** `SonarCloud Code Analysis` of a pull request's head commit does not succeed
- **THEN** its job `check` fails at the step `Code analysis`, and the pull request cannot be added to the queue
