## Why

The project owner: the channels stay inside the core behind the one interface; a new channel is easy to add to the
existing ones; all channels work through the one interface, hence one queue and one path.

The application already takes a list of channels, receives from each into the one intake and the one journal, and
answers a turn in the channel of its input; but `cmd/duq` builds and gives it the default channel alone, so a second
channel could not be talked in. And an approval's card is closed through the default channel of the running core,
whatever channel it was shown in.

## What Changes

- **The core runs every added channel.** A registered channel is added when its credential is kept under
  `channel/<name>` and the owner has an account in it. `cmd/duq` builds each of them through its adapter, has its
  platform accept its credential, and gives all of them to the agent. The default channel is one of them and is
  built as now, with its refusals and their texts. A message of the owner in any of them goes the one path, the
  intake, the journal and a turn, and is answered in the channel it came from.
- **A card is closed in the channel it was shown in.** An approval's card is closed through the channel its
  `approval.requested` names, not through the default channel of the core that decides it. The default channel is a
  value of the configuration, which an installation may be started with anew: a card shown before that loses its
  buttons where it is.
- **Adding a channel is one adapter.** It is stated as a requirement what a new channel takes: one adapter package
  with the one test of the port's contract, one line of the registry, one rule of the linter, and nothing in
  `internal/agent` or elsewhere in `cmd/duq`.

## Capabilities

### New Capabilities

- `channels-one-path`: the core runs every added channel through the one path.

### Modified Capabilities

None.

## Impact

Code: `cmd/duq` (`channel.go`: the added channels; `outside.go`: the channel adapters by name; `core.go`: the
channels given to the agent); `internal/agent` (`approval.go`: a card is closed through its channel); `AGENTS.md`;
`docs/capabilities.md`.

Stored: nothing new. No table, no row, no secret and no variable is added.

- Which channel is the default is kept in one place, the line `DUQ_DEFAULT_CHANNEL` of `.env`, which the installer
  writes; the core holds it only as the value it was started with.
- Which channels are added is not stored: it follows, at each start of the core, from the rows `channel/<name>` of
  the table `secrets` (`channel-choice`) and the rows of the table `channel_accounts` (`owner-identity`).

Dependencies: none added, none removed. No new process.

Deliberately absent:

- **No command that switches the default channel.** No `/channel`, no request to the node, no program that writes
  `DUQ_DEFAULT_CHANNEL` but the installer. It comes with the second adapter.
- **No way to add a second channel.** `duq credential` and `duq pair` address the default channel alone, and no
  second adapter exists. Until a change says how a channel that is not the default gets its credential and the
  owner's account, the core runs one channel. It comes with the second adapter. Not decided, not to be inferred.
- No move of a pending approval's card to another channel, and no second card.
- No degraded start: an added channel whose variable is missing or whose credential its platform refuses stops
  the core, as the default channel does.
- No per-channel queue, journal or agent: one intake, one journal, one runner.
