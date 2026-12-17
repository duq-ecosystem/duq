## 1. Channel port and registry

- [x] 1.1 `internal/channel`: `Adapter`, `Install`, `Credential`, `Texts`; `Channel.Check` (D-1)
- [x] 1.2 Tests of `internal/channel/telegram`: `New` names a missing or malformed variable; then `Adapter()` and
      `Check` (the former `CheckToken`)
- [x] 1.3 `internal/channel/registry`: `Get`, `Names` (D-2)

## 2. Installer

- [x] 2.1 Tests of `internal/install` over the registry: the channel menu, `DUQ_DEFAULT_CHANNEL`, the chosen channel's
      credential question and variable, the closing line, the old owner variable (D-3)
- [x] 2.2 `deploy/.env.example`: `DUQ_DEFAULT_CHANNEL` before the channels' variables; `internal/install`: the channel
      finder, the credential finders, the closing line, the old owner; `ask.go` removed
- [x] 2.3 End-to-end tests: SIGINT at `Channel [1-<n>]: `; Ctrl-C at the styled credential field after the channel menu

## 3. Core and `duq pair`

- [x] 3.1 `cmd/duq`: `config` without Telegram's fields; the default channel by the registry; `Check` at the start;
      `duq pair` by the registry with the adapter's texts (D-4)
- [x] 3.2 End-to-end test: a missing variable of the default channel's adapter stops the core with one line

## 4. Documents and checks

- [x] 4.1 `.golangci.yaml` (D-5), `docs/architecture.md` (A-3), `AGENTS.md`, `docs/capabilities.md`, `README.md`
- [ ] 4.2 Build, lint, image, tests, OpenSpec validation, govulncheck, gitleaks

## 5. Production verification

Each on a clean installation by the install command of `README.md`.

- [ ] 5.1 The first question is the menu `Channel` with `telegram — Telegram bot, a token from @BotFather`
- [ ] 5.2 A refused token shows `Telegram refused this token.` under `Telegram bot token`; the bot's token is accepted
      and `.env` holds it and `DUQ_DEFAULT_CHANNEL=telegram`
- [ ] 5.3 The pairing shows `Open this link in Telegram` and `Waiting for you in Telegram`; the installer closes with
      `It has written to you in Telegram.`
- [ ] 5.4 `hello` to the bot is answered in the same chat
