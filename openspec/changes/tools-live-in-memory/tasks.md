Each task is one scenario turned into a test, seen red for the reason expected, then the code that makes it pass.

## 1. The ports

- [x] 1.1 `Pipeline: The store of connectors keeps its contract in memory`: and
  `Pipeline: A decision is of the connector it was made for`: the cases of `SetConnected`, `SetState` and the
  decisions of `List` in the contract of `connectorstest`; `connectors.Store`, `connectors.Decisions`, the store in
  memory; `connectors.ToolStore`, `connectors.Tool` and `ReplaceTools` deleted
- [x] 1.2 `Pipeline: The servers in memory and the client of the servers keep one contract`: the cases of
  `Listing.Changed` and `Listing.Close`; `connectors.Listing`, `Servers.Change` of the servers in memory
- [x] 1.3 `Pipeline: The client hears a server say that its list changed` and
  `Pipeline: A server that cannot say its list changed is not listened to`: `mcp.Client.Tools` (D-4)

## 2. The manager

- [x] 2.1 `Pipeline: A held list is not read again`, `Pipeline: A server that says its list changed is read again`,
  `Pipeline: Closing the manager closes every held list`: `lists`, `Manager.listing`, `Manager.Close` (D-1, D-13)
- [x] 2.2 `Pipeline: The list holds what the server lists, without the tools that are off`,
  `Pipeline: A tool without a decision asks by the manager's rule`,
  `Pipeline: A connector that is not connected is not listed for the model`,
  `Pipeline: A server that does not answer its listing has no tools until it answers`,
  `Pipeline: A listing fails as the core when the core fails`: `served` (D-5, D-6, D-7)
- [x] 2.3 `Pipeline: The tools Duq offers of a list are chosen once`,
  `Pipeline: A server of many tools with long descriptions is offered whole`,
  `Pipeline: A listing past the bound of a response fails whole`: `offered`; `choose`, `Config.Tools` and the line
  `Left out:` deleted (D-9)
- [x] 2.4 `Pipeline: Connecting keeps the server and nothing of its tools`,
  `Pipeline: A connected server is not connected again`,
  `Pipeline: Connecting a connected server that fails says so`,
  `Pipeline: Connecting a connected server that signed Duq out gives a link`, and the texts of a connection and of
  its notice: `finish`, `connected` (D-5, D-8)
- [x] 2.5 `Pipeline: Tools are set by name, and all at once`, `Pipeline: An unknown connector, tool or state is
  named`, `Pipeline: Setting the tools of an unknown connector or of a failing server is told`,
  `Pipeline: All tools are named on the card`, `Pipeline: A decision is by the tool's name whatever the server says
  of the tool`: `SetTools` and its card (D-6)
- [x] 2.6 `Pipeline: The list names every connector with its tools and states`,
  `Pipeline: The list tells a server that does not answer`: `List`
- [x] 2.7 `Pipeline: The managing tools carry their marks`, `Pipeline: The commands map to the actions`,
  `Pipeline: An unknown form gets the usage`, `Pipeline: A name is made of a registry name or of a host`:
  `Refresh`, `connectors_refresh`, `/connectors refresh` and the reserved name deleted (D-12)
- [x] 2.8 `Pipeline: Removing deletes the server, its decisions and its secret`,
  `Pipeline: An approved call finds its tool after a restart` (D-10)

## 3. Postgres and the core

- [x] 3.1 `Pipeline: The migration keeps no connection and no secret of one`: `0007_connectors_anew.sql` (D-11)
- [x] 3.2 `Pipeline: The store of connectors keeps its contract on Postgres`: the adapter on the new tables
- [x] 3.3 `Pipeline: A bound that is absent or not above zero stops the core`: `ConnectorsConfig` without
  `ToolsLimit`; `deploy/.env.example`, `deploy/compose.yaml`; the core closes the manager; `AGENTS.md`

## 4. Checks

- [x] 4.1 `go build ./...`, `go vet ./...`, the linter, `go test -short -race -count=1 ./...`,
  `openspec validate --all --strict`

## 5. Production

- [x] 5.1 `The owner connects the servers again after the new version`
- [x] 5.2 Of `A server's tools are read again after a restart` and `A connection survives a restart`: after the
  core is started again `context7` is listed, and a tool of it set to `free` is called with no card and answers
- [x] 5.2.1 The rest of 5.2, the same scenarios: `/connectors` after the restart lists the tools as `free`; seen on
  `deepwiki`
- [x] 5.3 `A free tool answers a question`, `A tool that asks waits for the owner`, `Duq removes a server on the
  owner's word`; of `Duq frees a server's tools on the owner's word`, the card approved and the tools run with no card
- [x] 5.3.1 The rest of 5.3, `Duq frees a server's tools on the owner's word`: `/connectors` shows the tools as
  `free`; seen on `deepwiki`

## 6. The archive

- [ ] 6.1 Archive the change after the changes its proposal names: `openspec-archive-change`
