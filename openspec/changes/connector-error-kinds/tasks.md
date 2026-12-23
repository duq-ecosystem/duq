## 1. The port returns what happened as a value

- [x] 1.1 `connectorstest.ServersContract`: the cases of `The port connectors.Servers` (scenario "Pipeline: The
  servers in memory and the client of the servers keep one contract"), seen failing
- [x] 1.2 D-1, D-2: `connectors.Kind`, `connectors.Failure`, the three methods of `Servers`, the servers in memory;
  `ErrUnauthorized` goes

## 2. The client decides where it sees it

- [x] 2.1 Tests "Pipeline: The client of the servers names what a server answered", "Pipeline: An answer that is not
  one of MCP is the server's failure", "Pipeline: A response past the bound is too large with the bound" and
  "Pipeline: A sign-in names a response past the bound as every method does", then D-3 and D-4 in `client.go`
- [x] 2.2 Tests "Pipeline: A renewal the store fails is the call's error", "Pipeline: A refused renewal is
  unauthorized", "Pipeline: An unreachable token endpoint is not unauthorized", "Pipeline: A fetch that fails ends
  the sign-in with its error", "Pipeline: A refusal the fetch returns is the cause of the sign-in's failure",
  "Pipeline: A sign-in over SSE is refused before any request" and "Pipeline: A token endpoint that names an error
  ends the sign-in as a refusal", then D-5 and D-6 in `oauth.go`

## 3. The manager reads the value

- [x] 3.1 Tests "Pipeline: An error nobody saw a server make is the core's and removes nothing", "Pipeline: A kept
  connector whose server does not answer stays kept", "Pipeline: A server that cannot be reached after the key keeps
  the connector and its key" and "Pipeline: A connection that fails again keeps the connector and its sign-in under
  way", then D-7 and D-8 in `vault.go` and `manager.go`
- [x] 3.2 Test "Pipeline: A server that cannot be reached at a call begins no sign-in", then D-7 in `provider.go`
- [x] 3.3 The tests of the sign-in's ends pass on the failure's cause (D-6, D-7 in `signin.go`)
- [x] 3.4 Test "Pipeline: A removal that fails after the secrets is finished by the next" (D-9; the code stays)

- [x] 3.5 Test "Pipeline: A sign-in removed before a call renews it is the call's failure" on the whole text, then
  D-12 in `vault.go` and `provider.go`
- [x] 3.6 Tests "Pipeline: The list claims a sign-in only while its link is kept" and "Pipeline: A sign-in nobody
  finished is told", then D-13 in `Manager.List`

## 4. A schema is read where the definition is

- [x] 4.1 Test "Pipeline: A definition whose schema cannot be read is left out", then D-10 in `Manager.choose`
- [x] 4.2 Tests "Pipeline: A call of a tool with an unreadable schema is refused" and "Pipeline: A search over a
  tool with an unreadable schema fails with its name", then D-10 in `internal/discovery`

- [x] 4.3 Test "Pipeline: A kept tool whose schema cannot be read is not given to the model", then D-14 in
  `Manager.kept`

## 5. A notice not taken ends the run

- [x] 5.1 Test "Pipeline: A notice the journal does not take ends the core", then D-11 in `cmd/duq/core.go`

## 6. Checks

- [x] 6.1 `AGENTS.md`: the row of `internal/connectors`
- [x] 6.2 `go build ./...`, `go vet ./...`, the linter, `go test -short -race -count=1 ./...`,
  `go test -race -count=1 ./test/integration/...`, `govulncheck`, `gitleaks`, `openspec validate --all --strict`
- [x] 6.3 The working lines of `internal/connectors` and `internal/discovery`, without blank and comment lines,
  before and after, in the table `Size` of the design
- [x] 6.4 On the production installation: "Duq tells its owner that a restart ended a sign-in", "Duq tells
  its owner that a kill ended a sign-in"
- [x] 6.4.1 Of "Duq tells an address that is no MCP server and goes on", on the production installation: the refusal
  with its cause, and the message after it answered
- [x] 6.4.2 Of 6.4: of the scenario of 6.4.1, `/connectors` not naming `example-com`; "A server with a key is
  connected": seen on production on 23.12, version 0.3.5.4, with the server `ai.bowmark/bowmark`,
  which asks for a key and takes any word
- [x] 6.4.3 Of 6.4: "Duq tells its owner in its own words that a service refused the sign-in": `mcp.sentry.dev`,
  refused on its page of consent; "Duq tells its owner that a link nobody used is no longer good": `com.notion/mcp`,
  told 600 s after the link; both seen on production on 23.12
