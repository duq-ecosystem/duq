## 1. The page

- [ ] 1.1 `web/`: the Vite project, the generated client, `api.ts` (scenario "Every call carries the launch data");
      `proto/buf.gen.yaml`; the pipeline's Node.js, `npm test` and the check of the generated client
- [ ] 1.2 The list and the server's screen (scenarios "A switch calls the method", "Removing asks first")
- [ ] 1.3 Adding, the key and the sign-in (scenarios "A server of the catalogue is labelled", "The key goes by its method", "The return from a sign-in reads
      the server again")
- [ ] 1.4 The engine (scenario "A press switches after the confirmation")

## 2. The core

- [ ] 2.1 `Dockerfile`: the stage of the page; `internal/webapp`; the handler of the hub link serves it (scenario "The page
      is in the program")
- [ ] 2.2 `channel.Clients.SetClient`, the Telegram adapter, the agent's start

## 3. Documents

- [ ] 3.1 `docs/architecture.md`, `docs/capabilities.md`, `AGENTS.md`, `README.md`

## 4. Checks

- [ ] 4.1 `go build ./...`, the linter, the Go tests, `npm test`,
      `npx --yes @fission-ai/openspec@2.4.1 validate --all --strict`
- [ ] 4.2 After the deployment, every scenario without `Pipeline:` in the real Telegram, on a phone and on a
      computer
