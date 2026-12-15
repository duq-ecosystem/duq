# Install: one command sets Duq up

## Why

Duq is open source: a developer must get it running on their own server by one command copied from the README. Today
the README lists seven manual steps: copy and edit `.env`, find the owner's identifier with `curl`, install the engine
runtime, start the stack, sign the engine in, copy and install the node. Every one is a place to fail, and nothing
checks that the steps still work.

## What Changes

- **One install command.** `install.sh` in the repository root, run as root on the machine Duq will live on, leaves
  Duq running. It asks only what it cannot know: the bot token, and which engine. It finds the owner by a press of
  Start in the bot, generates the database password, installs the engine runtime with the vendor's own installer,
  signs the engine in on the terminal, starts the stack and installs the node. Run again, it upgrades and asks
  nothing.
- **The logic is Go.** `install.sh` only checks for root and Docker, takes the `duq` program out of the image and
  runs `duq install`. `compose.yaml` and `.env.example` are embedded in the program, so an installed machine needs no
  checkout of the repository.
- **Duq writes first.** At its first start the core sends its owner one message through every channel.
- **A signed-out engine says how to fix it.** A turn on a signed-out engine tells the owner to run the install
  command again; the engine works again after the sign-in without a restart of the core.
- **The pipeline installs Duq on every push.** The image is published as `latest` only after `install.sh` has
  installed it on the clean pipeline machine and a turn was answered there.
- `README.md`: the quick start and the upgrade are the one command.

### What is stored

| Where | What | Why it exists |
|---|---|---|
| Journal, event `owner.greeted` | That the owner was greeted through a channel | So that the greeting is sent once |
| `<dir>/.env`, `<dir>/compose.yaml`, `<dir>/duq`, `<dir>/duq-node` | The installed configuration and programs | One directory holds an installation; another directory holds another |

### Deliberately absent

- No sign-in through a messenger: the vendor's sign-in returns its result only to the terminal that started it.
- No choice of model, ports, names or directories by question: they come from `.env.example`, from the environment
  or from the engine adapter.
- No uninstall command, no second instance on one machine, no installation on a remote machine over SSH, no systems
  other than Linux. The install directory is a parameter, so that a second instance can be added by its own change.
- No onboarding conversation after the greeting.

## Capabilities

### New Capabilities

- `install`: one command installs and upgrades Duq; Duq greets its owner; a signed-out engine is reported.

### Modified Capabilities

None. The requirements of `foundation` and `telegram-text-turn` stay as they are.

## Impact

- New: `install.sh`, `embed.go` (root package `duq`), `cmd/duq/install.go`, `internal/install`, `test/install`,
  `test/doubles/docker`, `test/doubles/curl`.
- Changed: `internal/engine` (`ErrSignedOut`, `Adapter.SignedIn`, `Adapter.Setup`), `internal/engine/antigravity`,
  `internal/channel` (`Owner`), `internal/channel/telegram` (`Owner`, `FirstSender`), `internal/agent` (greeting),
  `cmd/duq` (`install`, `login --status`), `test/doubles/antigravity`, `.github/workflows/ci.yaml`, `README.md`,
  `AGENTS.md`, `docs/architecture.md` (A-9), `docs/capabilities.md`.
- New dependency: `golang.org/x/term`, to tell whether the installer runs on a terminal.
