## Why

The owner decided that the terminal asks only what cannot be asked anywhere else: the channel, the channel's own
credential, the pairing, and the engine. The engine is signed in on the terminal (`signin-terminal`), and the channel
itself is still fixed: the installer asks for a Telegram bot token by name, the pairing and the closing line of the
installer say "Telegram", and the core and `duq pair` read Telegram's variables themselves. The owner wants the choice
of the channel done in full now: the installer asks which channel, every platform's question and text comes from that
platform's adapter, and nothing outside the adapter (and the configuration) names a platform.

## What Changes

- **Channel registry.** `internal/channel/registry` lists the channel adapters by name, as `internal/engine/registry`
  lists the engine adapters: `Get(name)` and `Names()`. An adapter is added by one line.
- **Channel adapter.** The channel port gains `channel.Adapter`, the value an adapter package returns:
  - `New(log)`: the channel, configured from the adapter's own variables of the environment; an error names the
    variable.
  - `Pairing`: what the installer needs to pair the owner in the channel and make it the default channel, present
    only for an adapter whose channel implements the pairing (`channel.Pairing`: the pairing link and the wait for the
    owner's first message, besides sending and receiving):
    - `Description`: one line for the menu;
    - `Credential`: the variable that holds the channel's credential, its question (title, description, prompt) and
      its check, which returns the line shown when the platform refuses the answer;
    - `Texts`: the pairing's prompt of the link, the pairing's waiting line, and the closing line of the installer;
    - `OldOwner`: the variable in which a configuration older than `owner-identity` named the owner, or empty.
  - The Telegram adapter declares all of it; its variables, its token question and its texts move into it.
- **Installer.** A new first question `Channel`: the adapters with a `Pairing`, by name and description, as the engine is
  offered (a menu on a terminal, a numbered list without one; asked also when there is one option, as the engine is).
  The answer is `DUQ_DEFAULT_CHANNEL`. The chosen adapter's credential is asked with its own question and check; the
  credential variable of another adapter takes its value as any other variable. The closing line and the pairing's
  old owner variable come from the chosen adapter. `internal/install` no longer imports the Telegram adapter.
- **Core and `duq pair`.** Both build the default channel through the registry from `DUQ_DEFAULT_CHANNEL`. The core runs
  that one channel. `duq pair` shows the adapter's texts. `cmd/duq` no longer names Telegram or its variables.
- **Import rules.** Only `internal/channel/registry` imports a channel adapter; `internal/install` and `cmd/duq`
  import the registry and the port.

## Capabilities

### New Capabilities

- `channel-choice`: the owner chooses the channel in the installer; each channel adapter declares its own question,
  check and texts.

### Modified Capabilities

- `install`: the channel is the first question; the credential question, the pairing's texts, the old owner variable
  and the closing line are the chosen channel's.

What is stored:

- nothing new. `DUQ_DEFAULT_CHANNEL` is already in `.env` (change `signin-terminal`); the installer now writes the
  owner's choice into it. No table changes.

Deliberately absent:

- running several channels at once: the core runs the default channel only; a second channel is a later capability;
- a channel that does not implement the pairing in the menu: such an adapter has no `Pairing`, and neither the
  installer nor `duq pair` accepts it as the default channel;
- skipping the question when one channel is offered: the engine menu is asked with any number of engines, and the
  channel menu does the same;
- any change to the engine port or the sign-in.

## Impact

- `internal/channel`: `Adapter`, `Install`, `Credential`, `Texts`.
- `internal/channel/registry`: new.
- `internal/channel/telegram`: `Adapter()`, its configuration from the environment, its question, check and texts.
- `internal/install`: the channel question, the credential by the chosen adapter, the closing line and the old owner
  variable by the chosen adapter; `ask.go` removed.
- `cmd/duq`: the core's configuration and `duq pair` without Telegram's variables; the channel by the registry.
- `deploy/.env.example`: `DUQ_DEFAULT_CHANNEL` moves before the channels' variables, so that it is asked first.
- `.golangci.yaml`, `docs/architecture.md` (A-3), `AGENTS.md`, `docs/capabilities.md`, `README.md`.
- Libraries: none new. `github.com/caarlos0/env/v11`, used by `cmd/duq`, is also used by the Telegram adapter to read
  its variables.
