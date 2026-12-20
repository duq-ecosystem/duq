## ADDED Requirements

### Requirement: A command of the core is a value given to the application

The application SHALL know no command of the core by name. It SHALL take its commands as values of one interface
and run the one whose name the owner's message or press carries. A message of the owner with any other command SHALL
enter the journal. A press of anybody but the owner, or on a choice of no command, SHALL be ignored.

#### Scenario: Pipeline: The agent runs a command it was given

- **WHEN** the agent is built with a command named `probe` and the owner sends `/probe one two`
- **THEN** the command runs once with the words `one` and `two`, its reply is sent to the owner, and the journal
  gains nothing

#### Scenario: Pipeline: A press on a choice runs its command

- **WHEN** the owner presses a choice whose identifier is `probe:one`
- **THEN** the command `probe` runs once with the word `one`

#### Scenario: Pipeline: A stranger's press runs nothing

- **WHEN** somebody who is not the owner presses a choice whose identifier is `probe:one`
- **THEN** no command runs and nothing is sent

#### Scenario: The owner switches the engine as before

- **WHEN** the owner sends `/engine` and presses the button of another engine
- **THEN** Duq shows the engine it runs on with a button for every other engine, and after the press tells that it
  switches and answers on the chosen engine

#### Scenario: The owner lists the connectors as before

- **WHEN** the owner sends `/connectors`
- **THEN** Duq answers with the list of the connected servers and nothing of the message is kept in the journal

### Requirement: The application is built only from all its parts

The application SHALL refuse to be built when a part it needs is absent, when its default channel is not among its
channels, or when two of its commands have one name; the error SHALL name what is wrong. The approval gate SHALL
have no behaviour for an absent provider.

#### Scenario: Pipeline: The agent is not built without its gate

- **WHEN** the agent is built from parts without the approval gate
- **THEN** it is not built and the error names the gate

#### Scenario: Pipeline: Two commands of one name are refused

- **WHEN** the agent is built with two commands named `probe`
- **THEN** it is not built and the error names `probe`

### Requirement: The new packages keep the import rules

The pipeline SHALL fail when `internal/command` imports anything but the standard library, when
`internal/engine/transcript` is imported by a package other than the adapters of a vendor's CLI, or when
`internal/credentials/store` or `internal/api` is imported by a package other than `cmd/duq`.

#### Scenario: Pipeline: The linter holds the import rules of the new packages

- **WHEN** the linter runs on the repository
- **THEN** it reports no issue, and its configuration holds a depguard rule for each of the packages named above
