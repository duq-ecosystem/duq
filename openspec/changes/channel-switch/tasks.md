Each task of sections 1 to 5 is one turn of the cycle: the scenario named becomes one test, the test is seen to fail
for the reason expected, then only the code that passes it and every earlier test is written. A scenario marked
"regression" may pass on its first run. The change is implemented on `master` after pull request 267.

## 1. Every added channel

- [x] 1.1 `Pipeline: Two channels are one queue`; regression, in `internal/agent`
- [x] 1.2 `Pipeline: A turn of another channel shows its card in the default channel`; regression
- [x] 1.3 `Pipeline: A command cut short is resumed in the channel it was called from`; regression
- [x] 1.4 `Pipeline: A card is closed in the channel it was shown in`: the test fails (the removal is asked of
  `two`); D-8
- [ ] 1.5 `Pipeline: The core is given every added channel` and
  `Pipeline: A channel without an account of the owner is not run`: the test fails (`two` receives nothing); D-1,
  with `open.channels` as the adapters by name
- [ ] 1.6 `Pipeline: An added channel its platform refuses stops the core`; D-1
- [ ] 1.7 `Pipeline: The core runs a channel it was given by the registry alone`; regression after 1.5.
  `Pipeline: The core's composition root names no channel adapter`: the rules `only-channel-telegram` and
  `only-channel-adapter` hold it already, seen by an import added and removed

## 2. The command

- [ ] 2.1 `Pipeline: The channel command shows a choice for every other channel`: the test does not compile (no
  `channelcommand`); D-3, with the rules of the linter and
  `Pipeline: The linter holds the imports of the channel command`
- [ ] 2.2 `Pipeline: The channel command of one channel has no choice and no line`
- [ ] 2.3 `Pipeline: A name the command does not offer is refused before the node`; D-4
- [ ] 2.4 `Pipeline: A name asks the node with the identifier of the call`; D-4
- [ ] 2.5 `Pipeline: The running default channel is asked of the node and answered with the menu`,
  `Pipeline: The node's error of a channel switch is told` and
  `Pipeline: A channel switch that did not restart the core is told`; D-4
- [ ] 2.6 `Pipeline: The channel command resumes with the default channel and the choices`; D-5

## 3. The program

- [ ] 3.1 `Pipeline: A switch to another channel writes its one variable`: the test does not compile (no
  `install.SwitchChannel`); D-6
- [ ] 3.2 `Pipeline: A switch to the channel of the installation starts the stack alone`,
  `Pipeline: An unknown channel is refused and changes nothing` and
  `Pipeline: A channel switch whose stack did not start is not printed`; D-6
- [ ] 3.3 `Pipeline: A channel switch without its one argument prints the usage`: `programs.SwitchChannel` and the
  row of `cmd/duq`; `Pipeline: A flag a command does not have is refused` and
  `Pipeline: A status that answers no ends with 3` stay green

## 4. The node

- [ ] 4.1 `Pipeline: The link and the nodes in memory keep one contract`: the suite does not compile (no
  `SwitchChannel`); D-7: `node.proto`, `buf generate`, the port, the link, the nodes in memory.
  `Pipeline: A change that breaks a message of the node's service fails the pipeline` stays as it is
- [ ] 4.2 `Pipeline: A channel switch request is answered by the connected node` and
  `Pipeline: A channel switch that fails on the node returns its text and is logged`: `Node.SwitchChannel` and the
  handler; `Pipeline: A node whose readiness fails ends with its error` stays green
- [ ] 4.3 `Pipeline: A channel switch goes on when its tunnel ends`; regression after 4.2
- [ ] 4.4 `host.Installation.SwitchChannel` and its wiring in `cmd/duq-node`; the start of `duq` beside the node is
  one function of `host`

## 5. The core with the command

- [ ] 5.1 `Pipeline: A running channel without approvals is not offered`: the test fails (`/channel` is an input of
  a turn); D-2: the command built in `cmd/duq` and given to the agent
- [ ] 5.2 `Pipeline: The channel command leaves the journal as it was`; regression after 5.1
- [ ] 5.3 `Pipeline: The installer asks a status the program answers` stays green in `test/compose`

## 6. The repository

- [ ] 6.1 `AGENTS.md`: the new row of `internal/command/channelcommand`; the rows of `cmd/duq`, `cmd/duq-node`,
  `internal/nodes`, `internal/node`, `internal/node/host`, `internal/install`, `internal/programs` and
  `internal/channel/registry`. `docs/capabilities.md`: the row `channel-switch` becomes `in-progress`, with the
  order number the project owner gives it
- [ ] 6.2 `go build ./...`, the linter, `buf lint`, `go test -short -race -count=1 ./...`, `govulncheck`,
  `openspec validate --all --strict`
- [ ] 6.3 The description of the pull request gives, for every package of the table of `design.md`, the lines of
  working code and the linter's findings before and after
- [ ] 6.4 The checks of the pull request are green, and it is merged by rebase

## 7. Production

- [ ] 7.1 Deploy: the job `release` is green, and `GET /health` reports the commit
- [ ] 7.2 `The owner talks to Duq as before`
- [ ] 7.3 `The channel command shows the one channel`
- [ ] 7.4 `The running default channel is asked of the node`
- [ ] 7.5 `A channel Duq does not run is refused in the chat`
- [ ] 7.6 `The default channel is kept in the configuration alone`
- [ ] 7.7 Archive the change: `openspec-archive-change`, after `ports-true`, `pipeline-trust`, `node-ports`,
  `commands-apart` and `switch-owned-by-node`
