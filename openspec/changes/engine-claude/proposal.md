## Why

Duq has two engines: a vendor's runtime by subscription (Antigravity) and its own engine by API key. The third engine
of `A-11` is Claude by subscription: the owner of a Claude subscription gets Duq on Claude without an API bill. With a
third engine the models need their one place: a table of models by level, as the project had before the rewrite.

## What Changes

- A third engine adapter, `claude`: it runs the Claude Code CLI as one child process kept between steps and speaks its
  stream-json protocol, which is what the vendor's Agent SDKs do; there is no Go SDK.
- The CLI runs with no tools, no settings, no MCP servers and Duq's own system text in place of its own. Its sessions
  are a cache of the context, as with Antigravity.
- The sign-in is the subscription token of `claude setup-token`.
- **BREAKING** What a sign-in hands to Duq (the token of Claude, the API key of the native engine) is kept in the
  database, in the new table `credentials`, and no longer in a file of the engine's directory.
- **BREAKING** `models.json` names the model of every engine for the levels `default`, `cheap` and `strong`.
  `DUQ_ENGINE_MODEL` is removed from the configuration; the core calls the model of the level `default`.
- The installer offers three engines and installs the CLI with the vendor's installer.
- The conformance suite runs every scenario against three adapters.

## What is stored

- The table `credentials`, one row per engine: the key or the token its sign-in handed to Duq. It exists so that a
  sign-in is state like any other: in Postgres, in one place, surviving a new volume or a new server with the
  database.
- The CLI's session transcripts in the engine's directory (the volume `engine-data`), under `claude`.
- `models.json` in the repository, embedded into the programs.

No event and no variable is added; one variable is removed.

## Deliberately absent

- Tools, MCP servers, skills, subagents, hooks, images: their capabilities add them to every engine.
- Streaming of the answer and a choice of the reasoning effort beyond what a model identifier carries.
- A use of the levels `cheap` and `strong`: the table names them; the first capability that needs another level than
  `default` adds the level to a call.
- A model chosen by the owner of an installation: the table is the project's.
- The sign-in files of Antigravity in the database: its runtime writes and refreshes them itself, so they stay its
  own files in the engine's directory.
- Encryption of the table and a gateway that hands secrets out: the secrets gateway capability.
- A move of an existing key file into the table: no installation runs the native engine yet.
- Retries and waiting on a usage limit: a failed call fails the turn.
- Cost accounting and the CLI's rate limit events.
- Switching production to this engine: it is done by the owner's word after this change.

## Capabilities

### New Capabilities

- `engine-claude`: Duq runs on Claude by the owner's subscription.

### Modified Capabilities

- `architecture`: models are named by level in one table; what a sign-in obtains is kept in the database.
- `telegram-text-turn`: the core reads no model from its environment.
- `engine-native`: its model comes from the table; its key is kept in the database.
- `install`: three engines; no model in `.env`; the database runs during the sign-in.

## Impact

- `models.json`, `embed.go`, `internal/models` (new), `internal/engine` (`Setup.Model` removed, `Prompt` added),
  `internal/engine/claude` (new), `internal/engine/antigravity`, `internal/engine/native`, `internal/engine/registry`.
- `internal/engine` (`Credentials`), `internal/credentials/postgres` (new), `internal/migrations` (a third migration).
- `cmd/duq` configuration, `internal/install`, `compose.yaml`, `.env.example`.
- `test/doubles/claude` (new, with the recorded exchanges in `testdata`), `test/doubles/antigravity`,
  `test/conformance`, `test/e2e`.
- `docs/architecture.md`, `docs/capabilities.md`, `AGENTS.md`, `README.md`, `.golangci.yml`.
- No new dependency.
