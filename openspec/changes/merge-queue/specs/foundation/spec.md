## ADDED Requirements

### Requirement: A pull request reaches master through a merge queue

A pull request SHALL reach `master` only through the merge queue of the repository, merged by rebase once the
required checks pass on its merge group. The pipeline SHALL run the code analysis of SonarQube Cloud of every pull
request of this repository and of every push to `master`, in a job of its own, and that job SHALL fail when the
quality gate of the analysis fails.

#### Scenario: Pipeline: A pull request is analysed by the pipeline

- **WHEN** a pull request of this repository is opened or pushed to
- **THEN** its job `analysis` runs the analysis and ends as the quality gate does, and the pull request shows the
  analysis of SonarQube Cloud

#### Scenario: Pipeline: A pull request reaches master through the queue

- **WHEN** a pull request whose checks passed is added to the merge queue while `master` has moved since its branch
  was cut
- **THEN** it is merged into `master` by rebase without its branch being updated by hand, after the required checks
  passed on its merge group
