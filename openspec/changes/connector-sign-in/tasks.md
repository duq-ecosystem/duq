## 1. The public address

- [x] 1.1 Configuration of the core: `DUQ_PUBLIC_URL`, `DUQ_PUBLIC_ADDR`, `DUQ_CONNECTORS_SIGNIN_TIMEOUT`; the
      check of `DUQ_PUBLIC_URL` (scenario "A public address with a path stops the core")
- [x] 1.2 The public listener with `GET /oauth/client.json` (D-1; scenarios "The document names the client", "The
      public listener serves nothing else", the 404 of an empty address)
- [x] 1.3 `deploy/.env.example` and `deploy/compose.yaml`: the new variables, the port `DUQ_PUBLIC_PORT`, the
      service `edge` in the profile `edge` with its volume (D-2); the copy of the Caddy image named with its digest
- [x] 1.4 The installer's two questions, `DUQ_PUBLIC_HOST`, `DUQ_PUBLIC_EDGE`, `COMPOSE_PROFILES` by one function
      used by the installer and `duq switch` (D-2; the scenarios of the delta `install`)
- [x] 1.5 `test/compose`: `docker compose config` with the profile `edge` (D-6)

## 2. The sign-in

- [ ] 2.1 `mcp.Client`: a server's OAuth handler on the streamable transport; `SignIn`, a session without the call
      timeout (D-3)
- [ ] 2.2 `SignIns` and the callback (D-3, D-4): scenarios "The link carries what the specification asks", "The
      callback finishes the connection", "A server without a Client ID Metadata Document registers Duq", "A second
      request gets the same link", "An unknown state is refused", "A refusal of the service is told"
- [ ] 2.3 The texts of a 401 in `Manager` (D-3): scenarios "A server that cannot be signed in to says why", "An
      installation without a public address says what it needs", and "A server that asks for a sign-in is
      refused" of `external-connectors` with its new text
- [ ] 2.4 The kept sign-in (D-5): scenarios "The token goes with every call and nowhere else", "A renewed token is
      kept", "Removing the connector deletes its sign-in"
- [ ] 2.5 A sign-in that ended (scenario "A call of a server that signed Duq out gives a link")
- [ ] 2.6 The bounded link (scenario "A sign-in nobody finished is told"); `Connect` of a kept connector that is
      not connected, and `waits for a sign-in` in the list (scenario "A kept server that is not connected is gone
      on with")
- [ ] 2.7 `cmd/duq`: `SignIns` built from the configuration, its `tell` bound to the agent's sending of a text to
      the owner in the default channel, the callback on the public listener

## 3. Documents

- [ ] 3.1 `docs/architecture.md` (the public listener among the core's connections), `docs/capabilities.md` (38
      done at the archive), `AGENTS.md` (the rows of `internal/connectors`, `internal/connectors/mcp`, `cmd/duq`,
      `internal/secrets`, `deploy/compose.yaml`, `internal/install`), `README.md` (the question of the address)

## 4. Checks

- [ ] 4.1 `go build ./...`, `go tool -modfile=tools/deps/go.mod golangci-lint run`,
      `go test -short -race -count=1 ./...`, `go test -race -count=1 -p 1 ./test/...`,
      `npx --yes @fission-ai/openspec@2.4.1 validate --all --strict`
- [ ] 4.2 Pull request, CI green, merged by rebase, deployed. On production the owner's web server forwards
      `/oauth/` of the installation's domain to the public port; every scenario of the delta without `Pipeline:` is
      verified in the real Telegram with a real MCP server that asks for OAuth, on the engines `antigravity`,
      `claude` and `native`
