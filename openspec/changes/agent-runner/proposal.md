## Why

The full reading of `internal/agent` and `internal/api` (parts 2 and 3) found that the application's tests do not
run the application: they drive its private parts and carry their own copy of the runner's loop, so a defect of the
real loop passes every test; the doubles of the channel, engine and command ports are written by hand inside the
agent's tests and again in two other packages; the literal of the agent's parts is typed 47 times. In the code, the
end of the core's context is caught in eleven places though the runner catches it once, six functions answer
`(bool, error)` where `false, nil` means "stop quietly", one file holds four duties, the fold's state carries
functions that send to channels, and the routes of the core's HTTP port are declared in the composition root.

## What Changes

- The agent's tests enter through `New`, `Start`, `Run`, `Tell` and the channel's `Receive`, on doubles from
  `channeltest`, `enginetest` and `commandtest`; the hand-written doubles and the copies of the loop are deleted.
- The agent's code is cut to one place per duty; nothing the owner observes changes.
- `internal/api` owns the routes of the core's port.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `architecture`: the application is tested through what it offers, and stops in one place.

## Impact

Code: `internal/agent`, `internal/api`, `cmd/duq` (the mounting of the routes, the engine double of its tests),
`internal/engine/remote` (the engine double of its tests); new test-only packages `internal/channel/channeltest`,
`internal/engine/enginetest`, `internal/command/commandtest`. Stored: nothing; the journal's events keep their form.
Dependencies: none.
