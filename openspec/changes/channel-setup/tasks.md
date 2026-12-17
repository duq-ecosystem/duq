## 1. Configuration

- [x] 1.1 End-to-end test: the core with `DUQ_DEFAULT_CHANNEL=nothing` exits with 1 and the error of D-1
- [x] 1.2 `deploy/.env.example`, `deploy/compose.yaml`, `cmd/duq` `config`: `DUQ_DEFAULT_CHANNEL`, `setupChannel`;
      the two sign-in limits move to `config`

## 2. Channel port

- [x] 2.1 `internal/channel`: `Setup`, `Inbound.Message`, `Inbound.Sent`
- [x] 2.2 `internal/channel/telegram`: `Message`, `Sent`, `Delete` by `deleteMessage`

## 3. Engine port and adapters

- [x] 3.1 `internal/engine`: `Dialogue`, `Questions`, `Question`, `Progress`, `Step`, `Outcome`; `Adapter.Login` takes
      a `Dialogue`; `Stdio`, `Screen`, `Setup.Link` removed; the text of `ErrSignedOut`
- [x] 3.2 Tests of `internal/engine/claude` on the fixed screen size; then `Login` through the dialogue, without a
      terminal
- [x] 3.3 `internal/engine/native`: `Login` through `Ask`; the terminal reader removed
- [x] 3.4 Unit tests of `internal/engine/antigravity` on the recorded output of 1.5.32: the link, the limits with the
      fake `after`, the refused code; then `signin.go` (D-4)
- [x] 3.5 Contract test of the Antigravity adapter against the installed CLI; the import rule of `.golangci.yaml`

## 4. Questions

- [x] 4.1 Tests of `internal/questions/postgres` on its own Postgres: `Open`, `Answer`, `CloseOpen`, `Covers`
- [x] 4.2 `internal/migrations/0005_sign_in_questions.sql` and the adapter

## 5. The sign-in in the core

- [x] 5.1 Test of `internal/agent`: a default channel whose sends fail ends `Run` with the error and publishes a failed
      progress
- [x] 5.2 `internal/agent`: `Setup`, the dialogue, the sign-in loop, the routing of `accept`, the greeting after the
      sign-in, the signal from a signed-out turn (D-5, D-6)
- [x] 5.3 `proto/duq/signin/v1/progress.proto`, generated code; `internal/bus`: the subject, `Publish`, `Subscribe`
- [x] 5.4 `cmd/duq`: the progress by the bus, the question store, `agent.Setup`

## 6. Installer and `duq login`

- [x] 6.1 Tests of `internal/install/screen`: `Follow` styled and plain; the sign-in screen and the link hint removed
- [x] 6.2 `internal/install`: the new order (D-7); the installer's flow needs Docker and the channel, so it is verified
      on production (8.1, 8.12)
- [x] 6.3 End-to-end test: `duq login` without `--status` refuses; then `cmd/duq` `login` (D-8)

## 7. Documents and checks

- [x] 7.1 `docs/architecture.md` (A-3), `AGENTS.md`, `docs/capabilities.md`, `README.md`
- [x] 7.2 Build, lint, image, tests, OpenSpec validation, govulncheck, gitleaks

## 8. Production verification

Each on a clean installation by the install command of `README.md`, once per engine where it names one.

- [ ] 8.1 `.env` holds `DUQ_DEFAULT_CHANNEL=telegram`; the terminal asks nothing after the engine's choice and shows the
      steps of the sign-in, then `Duq is installed.`
- [ ] 8.2 `claude`: link and `Paste the code from the page.` in Telegram; the code disappears; `Signed in.`, the greeting,
      an answer
- [ ] 8.3 `native`: `Send the API key of the model provider.`; the key disappears; `Signed in.`, the greeting, an answer
- [ ] 8.4 `antigravity`: link and `Paste the authorization code from the page.`; the code disappears; `Signed in.`, the
      greeting, an answer
- [ ] 8.5 A wrong code, then any message, then the right one: the failure text, a new link, `Signed in.`; no answer left
      in the chat
- [ ] 8.6 The journal holds no answer of the sign-in
- [ ] 8.7 The core stopped while a question waits, an answer sent, the core started: the answer disappears, the text of
      the stale answer, a new link
- [ ] 8.8 A message of another Telegram account during the sign-in gets the private reply
- [ ] 8.9 Ctrl-C while the installer follows: `duq: interrupted`; the sign-in completes in the chat
- [ ] 8.10 The credential removed from `credentials` on a running core: `hello` gets `Turn failed: the engine is signed
      out.` and the sign-in; after it the next message is answered
- [ ] 8.11 The owner's message deleted by the channel (2.2) is gone from the chat
- [ ] 8.12 A second run of the install command with the engine signed in ends without following a sign-in
- [ ] 8.13 Ctrl-C in the pairing: `duq: interrupted` once, on a line of its own, the status 130
