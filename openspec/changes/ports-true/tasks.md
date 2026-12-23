The change is implemented on the tree `core-survives`, `connector-faults`, `runtime-contract` and `pipeline-trust`
leave. Each task of Go logic is done by the cycle of TDD: the scenario's test first, seen to fail for the reason
expected, then the code. A removal and a change of a type are done with the tests green before and after. The
estimate of the working lines of each group is in `design.md`, by the group's number.

## 1. The values of a node's name and key

- [x] 1.1 Test `Pipeline: The check takes a name of the pattern and refuses any other` on `nodes.ParseName` and `Pipeline: A key of another form is no key` on `nodes.ParseKey`, then `Name`, `Key`, `ErrInvalidKey` and their methods in `internal/nodes` (D-1)
- [x] 1.2 `cmd/duq`: `config.NodeName` is `nodes.Name`, the type `nodeName` goes; `node.go` parses the flag and then the line; `provision.NodeKey` takes the two values and `provision.ErrNodeKeyForm` goes. The tests of `Pipeline: The core keeps the hash of a node's key`, `Pipeline: A key of a wrong form is refused` and `Pipeline: A node name of a wrong form is refused` stay green with their texts unchanged
- [x] 1.3 Test `Pipeline: A name and a key are read from a variable`, then `cmd/duq-node` reads `nodes.Name` and `nodes.Key` and its two checks go; `node.NewService` and `node.Run` take the values
- [x] 1.4 `link.Authenticate` and `api.lookup` parse (D-1); then remove `nodes.ValidName`, `nodes.ValidKey`, `nodes.KeyHash` and the exported `NamePattern`. The tests of `Pipeline: A tunnel under another key, an unknown name or an invalid name is refused` and `Pipeline: Lookup with an invalid name` stay green

## 2. The port of the nodes

- [x] 2.1 `nodestest.Contract` with `Peer` and the cases of `Pipeline: The link and the nodes in memory keep one contract` (D-10), seen to fail on the nodes in memory; then `Memory.Connect` in place of `Hold` and `Fail`
- [x] 2.2 `nodes.Nodes` with `Version` in place of `Info`; `nodes.Info` goes; `link.Version`; the closure of `cmd/duq` given to `enginecommand.New` (D-2). The contract runs on the link with nodes joined over `bufconn`; the cases of `link_test.go` it now holds are deleted
- [x] 2.3 `api.Core` takes `nodes.Nodes`, `informer` goes; the body's name is the name asked. The four tests of `The core looks up a connected node` stay green, and `Pipeline: The consumers of the ports run on the ports in memory` is read off them
- [x] 2.4 Delete `TestMemoryRecordsTheRequestIdentifiersOfInformationAndSwitches`
- [x] 2.5 The contract case of a context ended before the call to a name without a node, and the whole text of a disconnect, seen to fail on the link; then `client` checks the context first and `answered` returns `errDisconnected` alone (D-2, D-3)
- [x] 2.6 Test `TestAKeyIsNeitherFormattedNorLogged`, then `Key.String`, `Key.GoString` and `Key.LogValue` (D-1)
- [x] 2.7 `nodestest.Name`, the one helper of a test that parses a name, in place of the four of the contract, the lookup, the link and the node

## 3. The link

- [x] 3.1 Test `Pipeline: A call the node does not serve is the node's answer, not a disconnect`, then `answered` as the `switch` of D-3. A status of the tunnel's end other than `Canceled`, or of no tunnel other than `Unavailable`, seen in the tests: stop and report
- [x] 3.2 `accept` finds the older tunnel in `AllReverseTunnels`; `kept`, `mu` and the import of `sync` go. The test of `Pipeline: A second tunnel of a name closes the first` stays green
- [x] 3.3 `value` on `metadata.ValueFromIncomingContext`; `name` and `first` go
- [x] 3.4 `link.New` takes `secrets.Store`; `Keys` goes

## 4. The name of a secret

- [x] 4.1 The contract case `Pipeline: The names of two kinds do not meet` in `secretstest.Contract`
- [x] 4.2 `secrets.Name` with `String`; the five functions return it; `secrets.Store` takes it (D-4); `internal/secrets/postgres`, `internal/secrets/secretstest`, `internal/credentials/store`, `internal/connectors/manager/vault.go`, `internal/provision`, `internal/nodes/link` and `cmd/duq/channel.go` follow. The contract of the port stays green in memory and in `test/integration`

## 5. Interfaces that go

- [x] 5.1 `agent.Parts.Gate` is `*approval.Gate`; `agent.Gate` goes. The tests of `Pipeline: The approvals of a step are named by the turn and their order` and `Pipeline: The agent is not built without a required part` stay green
- [x] 5.2 Test `Pipeline: A call with consequences is recorded frozen and its provider is not called` in place of the test of a recorder that fails; then `Recorder.Record(p Pending)` in `internal/approval`, `internal/agent` and the two test recorders
- [x] 5.3 `pairing.Owner` takes `identity.Identity`; `pairing.Owners` goes. The test of `Pipeline: The person who sends the code becomes the owner` stays green

## 6. The installer's machine

- [x] 6.1 `Machine.Version` in `internal/install` and `internal/install/compose`; `install.Core`, `compose.Core` and `DeployOptions.Core` go; `cmd/duq/deploy.go` builds the machine with the transport (D-6). The machine in memory of the tests gains the method. `Pipeline: A deployment reads the versions through the machine` is read off the run of `master` in 11.1

## 7. The channel's credential

- [x] 7.1 Test `Pipeline: The core and the status read the channel's credential by one function`, then `provision.Credential`, called by `CredentialAccepted` and by `defaultChannel` of `cmd/duq/channel.go` (D-7)

## 8. The node's side of the machine

- [x] 8.1 The strict rule `node-host`, the exclusion of `unnamed`, the lists of the rules `duq-node` and `node` (D-9, 2 to 4), with a probe for `Pipeline: The node's composition root starts no program` and `Pipeline: The node's application cannot import its side of the machine`
- [x] 8.2 Move `switch.go`, `ready.go` and `install.go` of `cmd/duq-node` to `internal/node/host` as `installation.go`, `readiness.go` and `unit.go`, exporting `Installation`, `Readiness` and `InstallUnit` (D-8). The tests of `duq-node install` stay in `cmd/duq-node` and stay green

## 9. The linter

- [x] 9.1 `deny: *machine` in `pairing`, `command-engine` and `toolschema`; a probe for `Pipeline: The linter refuses the machine in an inner package`
- [x] 9.2 The thirty-five rules `only-<package>` of the table "Who imports what" of `design.md`; probes for `Pipeline: A test that imports a package of the composition root alone fails the linter`; the run without probes is `Pipeline: The tests named in a row still import what the row names`. A test that imports against a row the table does not name: stop and report
- [x] 9.3 Delete the rule `application-tests`; a probe shows that a test of `internal/agent` that imports `internal/channel/telegram` still fails
- [x] 9.4 `unit-tests` denies `github.com/jackc/pgx` and `database/sql`; the two `forbidigo` patterns and their two exclusions; a probe for `Pipeline: A unit test that listens, dials or opens a database fails the linter`, each call and import in turn
- [x] 9.5 The strict rules hold for test files: `!$test` goes from every rule but `node`, whose tests have the rule `node-tests`; what only a package's tests import is listed in its rule under `Its tests also import`; the rule `only-<port>-<port>test` of each double refuses it in a file that is no test; the tests of `internal/atomicfile`, `internal/models`, `internal/version`, `internal/dialog`, `internal/nodes`, `internal/secrets`, `internal/tools` and `internal/approval`, whose rules are shared, are in their packages. Probes: a test of `internal/agent` that imports `processtest` or `screentest`, a test of `internal/node` that imports `os`, a file of `internal/api` that imports `nodestest` (D-9, 9 and 10)
- [x] 9.6 `forbidigo` also refuses `net.ListenIP`, `net.ListenMulticastUDP`, `net.DialIP`, `net.FileListener`, `net.FileConn`, `net.FilePacketConn`, `http.ListenAndServe`, `http.ListenAndServeTLS` and the two of `http.Server`, and in the files of a double; a probe in `internal/nodes/nodestest` (D-9, 6)
- [x] 9.7 The rows of `AGENTS.md` of `internal/models`, `internal/identity/postgres`, `internal/journal/postgres`, `internal/command/enginecommand`, `internal/channel/registry`, `internal/engine/registry` and `internal/engine/remote` name their one importer, and the rule `only-install-screen-screentest` holds the row of `screentest`; `only-engine-process` no longer lets `internal/engine/native` through, nor `only-engine-mcpbridge` `processtest`
- [x] 9.8 The sign-in tests of `internal/engine/claude` that `master` brought are split by owner: what the field does with a paste is tested beside the field in `internal/install/screen` (`paste_test.go`), what the adapter does with the answer it is given in `internal/engine/claude` on the dialogue of `enginetest`, with no screen and no pipe of the system; each scenario of `claude-token-paste` keeps a test of its name. The tests of `internal/engine/claude` import neither `internal/provision`, `internal/install/screen`, `screentest` nor `colorprofile`
- [x] 9.9 The new working lines no test ran: the readiness under no service manager, a unit test of `internal/node/host`; the readiness on a socket in `test/integration`; the contract case of a context that ends while its request waits
- [x] 9.10 After `pipeline-trust`: `host.Installation` is the struct of master's `installation`, without an environment of its own; `node-host` allows `internal/programs$`; the rule `only-programs` and the row of `internal/programs` name its six importers

## 10. Documents and checks

- [x] 10.1 `docs/architecture.md` (`A-2`, `A-3`, `A-11`) and the rows of `AGENTS.md`, as D-11 lists them
- [x] 10.2 The test of `Pipeline: The application returns the session it was given, unread`: the existing test of `internal/agent` that reads the session of the next step, extended to read `model.replied`; no working code changes
- [x] 10.3 Build, the linter, `go test -short -race -count=1 ./...`, `go test -race -count=1 -v ./...`, `openspec validate --all --strict`
- [x] 10.4 `openspec-verify-change`: the code does what the deltas say and nothing more; the working lines of Go and of `.golangci.yaml` added and removed, counted, go into the description of the pull request beside the estimate of `design.md`

## 11. Deployment and production

- [x] 11.1 Merge by rebase after the four changes; the run of `master` deploys; read `Pipeline: A deployment reads the versions through the machine` off that run
- [x] 11.2 On the production installation: `The server's node is connected under its name after the values`, `The node of the server stays connected under its name`, `The unit of the node is installed and started as before the move`
- [x] 11.3 On the production installation: `The owner approves a call after the gate is given as itself`, `The owner is answered and offered the engines after the ports are narrowed`
- [x] 11.3.1 Left of 11.3: `The kept secrets are read under their names after the type`: a connected server that has a
  key: seen on production on 23.12, version 0.3.5.4: the core started again, with the server `ai.bowmark/bowmark`,
  which asks for a key and takes any word
- [x] 11.4 A defect found in 11.1 to 11.3 is fixed, by a test first, before the change is called done: none was found
- [ ] 11.5 Archive `ports-true` after `structure-core`, `structure-agent`, `structure-install`, `pipeline-trust` and `connector-faults`
