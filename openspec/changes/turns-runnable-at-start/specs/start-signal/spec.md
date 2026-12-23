## MODIFIED Requirements

### Requirement: A command the core's end cut short is run again

A core that starts SHALL run every command whose turn the journal holds open, in the journal's order, with the
words the journal keeps, as it runs a command it received itself. An open turn of a command that is not among the
commands of the core SHALL be the error of the start, which names the turn and the command: the core runs no turn.

#### Scenario: A command cut short by a restart is answered after it
- **GIVEN** the production installation
- **WHEN** the owner sends `/connect` with the address of a server that answers nothing, and
  `docker compose restart duq` is run before the reply
- **THEN** once the core is healthy the owner receives the reply to `/connect` once, and is not told to send the
  command again

#### Scenario: Pipeline: A command the stop cut short is run by the next core with its words
- **GIVEN** a journal in memory, and an agent on it whose command `probe` waits for the end of its context
- **WHEN** the channel hands over the owner's `/probe one` and `/probe two`, the context of the run ends, and a
  second agent starts and runs on the same journal with a recording command `probe`
- **THEN** the second `probe` is called twice, with `one` and then with `two`, its two replies are sent, and a
  third agent on the same journal calls no command and sends nothing

#### Scenario: Pipeline: A cut command the core no longer has stops the start
- **GIVEN** a journal that holds an `input.received` of the kind `command` of the command `gone` with the origin
  `example:7` and nothing after it
- **WHEN** an agent without the command `gone` is started on it
- **THEN** `Start` returns `turn example:7 names the command "gone", which the core does not have`, and nothing is
  sent
