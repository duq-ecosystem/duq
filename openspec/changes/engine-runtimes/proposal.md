## Why

The full reading of the engine adapters of the vendors' runtimes (parts 6 and 7) found the frame of an engine
written twice, in `claude` and in `antigravity`; a bridge with three entrances into one state of a step, whose
public path no unit test can reach; a timeout with three branches and no test; wheels written by hand beside
libraries already in the module's graph; a version of the bridge's server invented as a literal; and tests named
by functions that restate flags and structures.

## What Changes

- What the two adapters share lies once in `internal/engine/process`; each adapter keeps what is its vendor's.
- The bridge has one state of a step and one way to take it; its handler is tested through what it offers.
- Nothing the owner observes changes. Nothing is stored. No dependency is added (the two libraries named in the
  design are in the module's graph already and become direct).

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `architecture`: what the adapters of a vendor's runtime share is written once.

## Impact

Code: `internal/engine/claude`, `internal/engine/antigravity`, `internal/engine/mcpbridge`,
`internal/engine/process`, `internal/engine/transcript`, `internal/credentials/*`, `internal/dialog` (tests),
`go.mod`.
