## Why

Duq answers only through a vendor's runtime by subscription. Its own engine, which calls a model by API, is the
target (`A-11`): with it nothing between the core and the model belongs to a vendor. The engine speaks the common
chat completion protocol, so the provider is a matter of configuration; the first one is DeepSeek.

## What Changes

- A second engine adapter, `native`: one HTTP call per step to `<URL>/chat/completions`, the whole context in every
  call, no session.
- The sign-in of this engine is its API key: `duq login` asks for the key, checks it with the provider and keeps it in
  the engine's directory. A key the provider refuses makes the engine signed out, with the same message to the owner
  and the same way to fix it as for a runtime.
- The installer offers both engines, installs no runtime for an engine that has none, and switches an installation
  to another engine when the install command names one.
- The engine port gains what the second engine made visible: a limit on the time of a call, and three errors every
  adapter reports the same way (an answer without text, an answer cut off, a refusal). The Antigravity adapter is
  brought to them.
- The conformance suite runs every scenario against both adapters.

## What is stored

- The file `key` in the engine's directory (the volume `engine-data`), mode `0600`: the API key. It lives next to
  what the Antigravity sign-in stores there, because it is obtained and replaced the same way, by the sign-in.
- Two variables in `.env`: `DUQ_ENGINE_URL` and `DUQ_ENGINE_TIMEOUT`.

No table and no event is added.

## Deliberately absent

- Tools, streaming of the answer, images: their capabilities add them to every engine.
- A choice of the reasoning effort and of the answer length: the provider's defaults apply.
- Retries, a second provider to fall back to, and waiting on a rate limit: a failed call fails the turn.
- Cost accounting and the provider's cache counters.
- A gateway between the core and the provider.
- Switching production to this engine: it is done by the owner's word after this change.

## Capabilities

### New Capabilities

- `engine-native`: Duq runs on its own engine with a model called by API.

### Modified Capabilities

- `architecture`: the engine conformance suite gains the time limit and the three common errors; a session is optional.
- `install`: two engines, an engine without a runtime, switching the engine.

## Impact

- `internal/engine` (`Config.URL`, `Config.Timeout`, `Setup.URL`, three errors), `internal/engine/native` (new),
  `internal/engine/antigravity`, `internal/engine/registry`.
- `test/doubles/chatapi` (new), `test/doubles/antigravity`, `test/conformance`, `test/e2e`.
- `internal/install`, `cmd/duq` configuration, `compose.yaml`, `.env.example`.
- `docs/architecture.md` (`A-10`), `docs/capabilities.md`, `AGENTS.md`, `README.md`.
- No new dependency: the adapter uses `net/http` and `encoding/json`.
