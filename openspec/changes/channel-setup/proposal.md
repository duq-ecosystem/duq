## Why

Three attempts to make the engine's sign-in link usable in the installer's terminal failed for the owner: a link in a
terminal neither opens nor copies reliably. The owner decided that the terminal does only what cannot be done
anywhere else, and that everything after it happens where the owner talks to Duq:

- In the terminal the owner chooses the channel, gives the channel's own credential, is paired, and chooses the engine.
  Nothing else.
- Everything after that is a dialogue in the owner's default channel, led by the core itself. The core starts right
  after the pairing, finds its engine signed out, and signs it in with the owner there. A later sign-in (a token that
  expired, an engine that was switched) is the same dialogue and needs no access to the server.
- The dialogue goes through the channel port only; nothing outside a channel adapter knows a platform, and nothing
  outside an engine adapter knows a runtime's peculiarity.

## What Changes

- **Default channel.** `DUQ_DEFAULT_CHANNEL` in `deploy/.env.example` (`telegram`), written by the installer like every
  other variable, read by the core. The core refuses to start when it names no channel it runs, or one that cannot
  lead a setup dialogue.
- **Channel port.** A channel that can lead the setup dialogue implements `channel.Setup`: the methods of `Channel`
  and `Delete`, which removes a message of the owner. `Inbound` gains `Message`, the platform's identifier of the
  message for `Delete`, and `Sent`, the time the platform says it was sent. The Telegram adapter implements it with
  `deleteMessage`.
- **Engine port.** A sign-in is declared uniformly: `Adapter.Login(ctx, cfg, engine.Dialogue)`, where `Dialogue` has
  two steps, `Link` (show the owner a link) and `Ask` (ask the owner for a value). The outcome is reported by the core.
  `engine.Stdio`, `engine.Screen` and `Setup.Link` are removed.
  - `claude`: link and code, on the pseudo-terminal it already reads (its workaround stays in its adapter).
  - `native`: asks for the API key; a refused key ends the attempt.
  - `antigravity`: link and code, read off `agy login --no-browser` on a pseudo-terminal: a new workaround inside its
    adapter, with a comment and a contract test against the installed CLI.
- **The sign-in dialogue in the core.** The core signs its engine in through the default channel when it starts with
  the engine signed out, and when a turn fails because the engine is signed out. Each value the owner sends is taken
  and the owner's message is deleted at once. A failed attempt is reported and the owner starts the next one by
  sending any message. The owner's answers never become a turn and never enter the inbox or the journal; a message of
  somebody else gets the usual private reply. The greeting of the first start waits until the engine is signed in.
- **Progress on the bus.** The core publishes each step of a sign-in as `duq.signin.v1.Progress` on the subject
  `duq.signin.progress`. The installer follows it and ends when the engine is signed in.
- **Installer.** New order: configuration, pairing, start of the stack, node, then the progress of the sign-in in the
  channel. It runs no sign-in. Ctrl-C ends the installer, not the dialogue.
- **`duq login`.** The terminal sign-in is removed; `duq login --status` stays, for the installer.
- **Terminal screen.** The sign-in's link, code field and link hint are removed from `internal/install/screen`; the
  pairing's link, hint and QR code stay. The screen gains `Follow`, which shows lines while it waits.
- **Texts.** A turn on a signed-out engine fails with `the engine is signed out.`, and the sign-in starts.

## Capabilities

### New Capabilities

- `channel-setup`: the owner signs Duq's engine in through a dialogue in the default channel, led by the core.

### Modified Capabilities

- `install`: the installer runs no sign-in; it follows the sign-in in the channel; the greeting waits for the
  sign-in; a signed-out engine starts the sign-in.
- `architecture`: `duq login` no longer signs the engine in.
- `engine-claude`: the sign-in's link and code go through the dialogue; no terminal is needed.
- `engine-native`: the key is asked in the dialogue; the terminal key question is removed.

## Impact

- `internal/channel`, `internal/channel/telegram`: `Setup`, `Inbound.Message`, `Inbound.Sent`, `Delete`.
- `internal/engine` and its three adapters: `Dialogue`, `Questions`, `Progress`; the new `Login`; the Antigravity
  sign-in on a pseudo-terminal (`internal/engine/antigravity/signin.go`) and its contract test.
- `internal/agent`: the sign-in dialogue, the routing of the owner's answers, the greeting after the sign-in.
- `internal/questions/postgres`, `internal/migrations/0005_sign_in_questions.sql`: the store of the questions.
- `proto/duq/signin/v1/progress.proto`, `internal/bus`: the progress message, its subject, `Publish` and `Subscribe`.
- `internal/install`, `internal/install/screen`, `cmd/duq`: the new order, `Follow`, the reduced `duq login`.
- `deploy/.env.example`, `deploy/compose.yaml`: `DUQ_DEFAULT_CHANNEL`.
- `docs/architecture.md` (A-3 imports), `.golangci.yaml` (import rules), `AGENTS.md` (structure),
  `docs/capabilities.md` (the row of `channel-setup`), `README.md` (where the engine is signed in).
- Libraries: none new. `github.com/creack/pty` is now also used by the Antigravity adapter.

What is stored:

- the table `sign_in_questions`: one row per question a sign-in asked the owner, with the time it was asked and the
  time its answer was taken. It is the one place that says which messages of the owner are answers of the dialogue
  rather than conversation. A channel delivers a message again when the core stopped before confirming it, so the core
  must recognise an answer after a restart, delete it and keep it out of the inbox; the time of the question is the
  only thing that tells it so. The rows are kept: a few per sign-in.
- nothing else. The state of a sign-in in progress that cannot survive a restart (the runtime's sign-in process and
  its pending link) is not stored: after a restart the core starts a new sign-in with a new link.

Deliberately absent:

- a sign-in in the terminal, for any engine, and the terminal's link, hint and QR code of a sign-in;
- a choice of the default channel in the installer and the channel registry: with one channel there is nothing to
  choose; the change `channel-choice` adds them, and removes every name of Telegram outside its adapter that exists
  today (the token question, the pairing's texts, the installer's closing note, the core's configuration);
- buttons or other rich elements in the dialogue: plain text only;
- a time limit on the owner's answer, a retry of a failed attempt without the owner, and any timer but the two
  existing limits of a sign-in that reads its runtime's screen;
- a resumption of an interrupted sign-in after a restart: its runtime process is gone, so the core starts anew;
- the sign-in in any channel but the default one;
- polling of the core's state by the installer: it follows events.
