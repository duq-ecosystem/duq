## ADDED Requirements

### Requirement: A commit states by its type whether the owner observes it
The subject of every commit SHALL be `<type>(<change>): <sentence>`. The type SHALL be `feat` for a commit that
completes something new the person who talks to Duq can do, whatever the number of rows of `docs/capabilities.md`
it took; `improve` for one that makes something the person could already do behave in a new way; `fix` for one that
makes Duq do what its requirements in force said; and `refactor`, `test`, `docs`, `spec`, `ci`, `build` or `chore`
for one the person does not observe.

#### Scenario: Pipeline: A commit outside the template is refused with the template
- **WHEN** a pull request holds a commit whose subject is `some-change: a sentence`
- **THEN** the step `Commits` of its job `check` fails, and its output ends with the template
  `<type>(<change>): <sentence>`, the types, and the section "Commit messages" of `AGENTS.md`

#### Scenario: Pipeline: A commit of a merge group is checked as a commit of a pull request is
- **WHEN** a pull request whose every commit follows the template is added to the merge queue
- **THEN** the step `Commits` of the merge group's job `check` is green and names the commits of the group

### Requirement: A released commit carries the note for the user in its body
The body of a commit of the type `feat`, `improve` or `fix`, without its trailers, SHALL be the note of its release:
lines in English, in Duq's voice, each one thing the person who talks to Duq can do now or notices. The pipeline
SHALL refuse a pull request with such a commit whose body holds trailers alone or nothing.

#### Scenario: Pipeline: A fix without a note is refused
- **WHEN** a pull request holds a commit `fix(some-change): a sentence` whose body is the trailer `Co-Authored-By`
  alone
- **THEN** the step `Commits` of its job `check` fails and says that a commit of the type `feat`, `improve` or `fix`
  tells in its body what the person notices

### Requirement: The type names the part of the version that rises
Each commit of the type `feat` SHALL raise `minor` by one, `improve` `patch` and `fix` `fix`, each in a release of
its own; a raised part SHALL return the parts after it to `0`. A commit of another type SHALL release nothing.
`major` SHALL rise only on the project owner's word, by a pull request that writes `internal/version/VERSION` and
the notes itself.

#### Scenario: Pipeline: A capability raises the second part and resets the lower ones
- **GIVEN** `master` on the version `0.3.0.2`
- **WHEN** a pull request with one commit of the type `feat` is merged
- **THEN** the repository gets the tag and the GitHub release `0.4.0.0`

#### Scenario: Pipeline: Two capabilities merged one after the other are two releases
- **GIVEN** `master` on the version `0.4.0.0`
- **WHEN** two pull requests, each with one commit of the type `feat`, are merged one right after the other
- **THEN** the repository gets the releases `0.5.0.0` and `0.6.0.0`, the notes of each the body of one of the two
  commits, in the order the two were merged

#### Scenario: Pipeline: A commit the owner does not observe releases nothing
- **WHEN** a pull request whose commits are of the types `refactor` and `test` is merged
- **THEN** the job `raise` of the push prints `no commit waits for a release` and opens no pull request

### Requirement: The pipeline releases a commit by a pull request of its own
After a push to `master`, with no release pull request open, the pipeline SHALL take the first commit of a released
type after the one the last release named, and open, as the project's GitHub App, the pull request of the branch
`release`: one commit `chore(release): <version>` that writes `VERSION` and `internal/version/notes/<version>.md`,
the taken commit's note, and names that commit in the trailer `Released`. The pipeline SHALL put it into the merge
queue.

#### Scenario: Pipeline: A merged fix is released without anybody's action
- **GIVEN** `master` on the version `0.3.0.0`
- **WHEN** a pull request with the commit `fix(some-change): a sentence`, whose body is one line, is merged
- **THEN** the job `raise` of the push opens the pull request `chore(release): 0.3.0.1`, whose commit writes
  `0.3.0.1` into `VERSION`, that line into `notes/0.3.0.1.md`, and has the trailer `Released` with the hash of the fix
- **AND** the queue merges it, and the job `release` of that push creates the tag and the GitHub release `0.3.0.1`
  with that line as its notes

### Requirement: The template of a commit message is told in one place
`AGENTS.md` SHALL hold the section "Commit messages": the template, the types with the part each raises, and one
worked example for each of `feat`, `improve`, `fix` and a type that releases nothing. `CONTRIBUTING.md` and the
template of a pull request SHALL refer to that section and SHALL NOT restate it.

#### Scenario: Pipeline: The refusal of a commit names where the template is
- **WHEN** the step `Commits` refuses a commit
- **THEN** its output names the section "Commit messages" of `AGENTS.md`
