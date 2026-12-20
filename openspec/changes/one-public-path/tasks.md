## 1. One way

- [ ] 1.1 `internal/install`: the one question, the profile by the address, the removed variable, line and port
      (scenarios of "The installer asks one question about the public address" and "Duq serves its public
      address itself")
- [ ] 1.2 The check of the ports (scenarios "A taken port stops the installer", "A running edge is not checked
      against itself"); `cmd/duq` gives the real check
- [ ] 1.3 `deploy/compose.yaml`: no published public port of the core, the health check of `edge`;
      `deploy/.env.example`; `test/compose` (scenario "The edge is healthy by its own address"), `test/integration`

## 2. Documents

- [ ] 2.1 `docs/architecture.md`, `AGENTS.md`, `README.md`

## 3. Checks

- [ ] 3.1 `go build ./...`, the linter, `go test -short -race -count=1 ./...`, `openspec validate --all --strict`
- [ ] 3.2 On production, after the ports are free: scenarios "The owner gives the installation its address" and
      "Duq obtains the certificate of its address"; a sign-in to an MCP server through the new edge
