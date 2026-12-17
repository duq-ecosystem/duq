## Context

After `signin-terminal`, `duq install` asks, in the order of `deploy/.env.example`: the Telegram bot token
(`internal/install/ask.go`, which imports `internal/channel/telegram` and checks the token with `telegram.Username`),
then the engine (a menu of `internal/engine/registry`). `DUQ_DEFAULT_CHANNEL` takes the value `telegram` of
`.env.example`. The pairing (`cmd/duq/pair.go`) builds the Telegram channel from `DUQ_TELEGRAM_*` and shows
`Open this link in Telegram` and `Waiting for you in Telegram`; the installer ends with `It has written to you in
Telegram.`; an old `.env` names its owner in `DUQ_TELEGRAM_OWNER_ID`, a name kept in `internal/install/pair.go`. The
core reads `DUQ_TELEGRAM_*` in its own `config`, builds the Telegram channel, checks its token with
`telegram.Channel.CheckToken` at the start, and finds the default channel among the channels it runs by name.

## Goals / Non-Goals

**Goals:** the installer asks which channel; everything a platform needs to be asked, checked and named comes from its
adapter; outside `internal/channel/telegram`, `deploy/` and the tests that run the programs with a configuration, no
package names Telegram or its variables.

**Non-Goals:** several channels at once; changes to the engine port or the sign-in dialogue.

## Decisions

### D-1. The channel adapter

`internal/channel` gains:

```go
// Adapter is one channel adapter.
type Adapter struct {
	// New returns the channel, configured from the adapter's own variables of the environment. An error names the
	// variable. It makes no call to the platform.
	New func(log *slog.Logger) (Channel, error)
	// Pairing is what the installer needs to pair the owner in the channel and make it the default one; nil for an
	// adapter whose channel does not implement the pairing. With it, New returns a channel that is also a Pairing.
	Pairing *Install
}

// Install is how the installer offers a channel and sets it up.
type Install struct {
	// Description is one line of the menu: what the channel is and what it needs.
	Description string
	Credential  Credential
	Texts       Texts
	// OldOwner is the variable in which a configuration older than the pairing named the owner's identifier in the
	// channel; empty for none.
	OldOwner string
}

// Credential is the secret the channel needs from the owner, kept in one variable of the configuration.
type Credential struct {
	Variable string
	// Title, Description: the styled question; Prompt: the plain one.
	Title, Description, Prompt string
	// Check returns the line to show when the platform refuses answer, or an error that ends the installer. value
	// returns another variable of the configuration.
	Check func(ctx context.Context, answer string, value func(ctx context.Context, key string) (string, error)) (string, error)
}

// Texts are what the installer and the pairing say about the channel.
type Texts struct {
	// Link is the prompt of the pairing's link; Waiting the line while the pairing waits; Written the closing line of
	// the installer.
	Link, Waiting, Written string
}
```

The port's `Channel` gains `Check(ctx) error`: the platform accepts the channel's credential; the core calls it at the
start (what `CheckToken` did). `Channel` has four methods (A-4).

The Telegram adapter's `Adapter()` returns:

- `New`: reads `DUQ_TELEGRAM_BOT_TOKEN`, `DUQ_TELEGRAM_API_URL` (an `http` or `https` URL) and
  `DUQ_TELEGRAM_POLL_TIMEOUT` with `github.com/caarlos0/env/v11`, every one required and not empty; an error names the
  variable as the core does today (`DUQ_TELEGRAM_API_URL: …`).
- `Pairing.Description`: `Telegram bot, a token from @BotFather`.
- `Pairing.Credential`: `DUQ_TELEGRAM_BOT_TOKEN`, title `Telegram bot token`, description
  `Create a bot with @BotFather and paste its token.`, prompt `Telegram bot token (create a bot with @BotFather): `;
  `Check` asks `Username` at the value of `DUQ_TELEGRAM_API_URL` and returns `Telegram refused this token.` for
  `ErrTokenRefused`.
- `Pairing.Texts`: `Open this link in Telegram`, `Waiting for you in Telegram`, `It has written to you in Telegram.`
- `Pairing.OldOwner`: `DUQ_TELEGRAM_OWNER_ID`.

`Check` of the channel is the former `CheckToken`, unchanged.

### D-2. The registry

`internal/channel/registry`, as `internal/engine/registry`: `adapters()` returns the map `"telegram":
telegram.Adapter()`; `Get(name)` returns it or `no channel adapter named "<name>"`; `Names()` the sorted names. It is the only package
that imports a channel adapter.

### D-3. The installer

- `deploy/.env.example` holds `DUQ_DEFAULT_CHANNEL` before every channel's variables, so that the configuration asks
  for the channel first, then its credential, then the engine.
- `DUQ_DEFAULT_CHANNEL` is found out by `channel`: the options are `Names()` whose adapter has a `Pairing`, each with its
  `Pairing.Description`, through `Screen.Choose(ctx, "Channel", options)`, the call the engine uses. One option is asked
  as the engine is: the menu on a terminal, `1) <name>` and `Channel [1-1]: ` without one.
- The finders of the configuration gain, for each adapter with a `Pairing`, its `Credential.Variable`. The finder resolves
  `DUQ_DEFAULT_CHANNEL`; for the chosen adapter it asks `Screen.Ask` with the adapter's question and a check that calls
  `Credential.Check` with the configuration's `value`; for any other adapter the variable takes its value of
  `.env.example`, as a variable without a finder does. A kept value or one of the environment wins over the finder, as
  for every variable.
- The closing note is the chosen adapter's `Texts.Written`.
- The pairing's old owner variable is the chosen adapter's `OldOwner` (none when empty).
- `internal/install/ask.go` and the constants `keyToken`, `keyAPIURL` are removed; `internal/install` imports
  `internal/channel` and `internal/channel/registry`, not `internal/channel/telegram`.

### D-4. The core and `duq pair`

- `cmd/duq`'s `config` loses the three Telegram fields. `channels(log)` becomes `defaultChannel(log)`:
  `registry.Get(DUQ_DEFAULT_CHANNEL)`, unknown: `DUQ_DEFAULT_CHANNEL: no channel named "<name>" is run by the core`
  (the error of `signin-terminal`); `New(log)`. The core runs this
  one channel; `server.run` calls its `Check` where it called `CheckToken`.
- `duq pair` reads `DUQ_POSTGRES_DSN` and `DUQ_DEFAULT_CHANNEL`, builds the channel the same way, requires a
  `channel.Pairing` (`DUQ_DEFAULT_CHANNEL: the channel <name> cannot pair the owner`), and shows the adapter's
  `Texts.Link` and `Texts.Waiting`. `duq pair --external-id` pairs in that channel.
- `cmd/duq` imports `internal/channel` and `internal/channel/registry`, not `internal/channel/telegram`.

### D-5. Import rules

`.golangci.yaml`: `install` allows `internal/channel$` and `internal/channel/registry$` instead of
`internal/channel/telegram$`; a new list `channel-registry` allows the standard library, the port and the adapters; a
list denies `internal/channel/telegram` to every package but `internal/channel/registry`; `channel-telegram` allows
`github.com/caarlos0/env/v11`. `docs/architecture.md` A-3 says the same.

### D-6. Choices where the owner's decisions leave a detail open

1. One channel is still asked, as one engine would be: the installer has one rule for a menu.
2. The core runs only the default channel: it is the only one whose credential the installer asks for.
3. A channel adapter without `Pairing` is not offered and cannot be the default; none exists today.
4. The pairing's texts are fields of the adapter, not composed from its name: "in Telegram" is the platform's word.
5. The credential check gets the configuration's resolver, so that the adapter reads its own API address without the
   installer knowing it.
6. The old owner variable of the configuration before `owner-identity` is declared by the adapter, so that the
   installer does not name it.

## Testing

- `Pipeline:` unit tests of `internal/install`, over every name of `internal/channel/registry` with a `Pairing`, never
  one adapter by name: the menu offers exactly the adapters with a `Pairing`, with their descriptions; the chosen name is
  `DUQ_DEFAULT_CHANNEL`; the chosen adapter's credential question is asked with its prompt and its value lands in its
  variable; the closing note is the chosen adapter's; the old owner variable is the chosen adapter's.
- `Pipeline:` end-to-end: the installer's first question is `Channel [1-<n>]: ` (n from the registry) and SIGINT
  there ends it; on a terminal Ctrl-C at the credential field after Enter on the channel menu ends it.
- `Pipeline:` the linter: no package but the registry imports the Telegram adapter.
- On production: the menu, the token, the pairing's texts, the closing line.

## Risks / Trade-offs

- An adapter that declares a `Pairing` but returns a channel that is not a `channel.Pairing` is found at the pairing,
  with an error that names `DUQ_DEFAULT_CHANNEL`.
- `deploy/.env.example` order is behaviour: the channel's line must stay before its variables.

## Migration

None: `.env` keeps `DUQ_DEFAULT_CHANNEL` and the Telegram variables; a run of the installer on an existing `.env`
asks nothing.
