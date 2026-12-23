## 1. The port and the client

- [x] 1.1 `Pipeline: A server keeps between two calls of a session what the first told it`: the test does not
  compile (no `Client.Open`); `connectors.Servers.Open` and `connectors.Session`, `mcp.Client.Open` and its session;
  `connectors.Listing`, and `session`, `listens` and `revisionListens` of the client, go
- [x] 1.2 `Pipeline: A session the server ended is ended and its request is the server's failure`; D-3, D-4
- [x] 1.3 `Pipeline: A session the server refused Duq in is ended`; D-3
- [x] 1.4 `Pipeline: A session renews its sign-in after the request that opened it ended`: the test fails with the
  sign-in kept in the context of the opening (`context canceled`), and with the token endpoint's error unmarked
  (Duq's error); D-5, D-6
- [x] 1.5 `Pipeline: The client hears a server say that its list changed`,
  `Pipeline: A server that cannot say its list changed is not listened to`: the tests read in a session; D-2
- [x] 1.6 The servers in memory open sessions, and `ServersContract` follows the port

## 2. The manager

- [x] 2.1 `Pipeline: Every request to a server is of its one session`: the test does not compile (no `Opened`);
  `Manager.session`, and `listing` and `call` through it; D-1
- [x] 2.2 `Pipeline: A session the server ended is opened anew at the next use`; D-3
- [x] 2.3 `Pipeline: A server that says its list changed is read again`: the list is read again in the one session;
  regression after 2.1

## 3. Documents and checks

- [x] 3.1 `AGENTS.md`: the rows of `internal/connectors` and `internal/connectors/manager`
- [x] 3.2 `go build ./... && go vet ./...`, the linter, `go test -short -race -count=1 ./...` and
  `openspec validate --all --strict` pass
- [x] 3.3 The jobs `check`, `image` and `analysis` of the pull request 330 are green

## 4. Production

- [x] 4.1 `A server keeps what a call told it for the next call`: seen on production on 23.12, with a server of the
  registry that keeps a basket for its session
- [x] 4.2 Of `A server's tools are read again after a restart`: the core started again calls a `free` tool of
  `context7` and answers, on the production installation
- [x] 4.2.1 The rest of 4.2, the same scenario: `/connectors` after the restart lists the tools as `free`; seen on
  `deepwiki`

## 5. The archive

- [ ] 5.1 Archive the change: `openspec-archive-change`, after `tools-live-in-memory`
