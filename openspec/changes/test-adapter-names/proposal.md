## Why

`AGENTS.md` forbids a test that names a specific adapter. After `structure-remainder` no test outside the Telegram
adapter names it, but unit tests outside the engine adapters still name the engines `native`, `claude` and
`antigravity`: in `internal/secrets/postgres`, `internal/credentials/store`, `internal/nodes/link`,
`internal/command/enginecommand`, `internal/install/screen`, `internal/engine/remote`, `cmd/duq` and
`cmd/duq-node`. A test that names an adapter breaks when the adapter is renamed or removed, though its subject is
not that adapter.

## What Changes

- A unit test whose subject is not an engine adapter uses a name that is no adapter's (`one`, `two`, `example`)
  where the code under test takes any name, and the names of `internal/engine/registry` where the code under test
  builds a registered engine.
- No working code changes.

Stored: nothing new.

Deliberately absent:

- `test/integration` and `test/compose` keep the names: their subject is the vendor's CLI or the installation of a
  named engine on the real Docker Compose.
- The tests inside an adapter's own package keep its name.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `test-pyramid`: gains the requirement that a unit test outside an adapter names no adapter.

## Impact

The test files of the eight packages named above.
