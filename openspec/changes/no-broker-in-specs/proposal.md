## Why

Duq has no message broker: `docs/architecture.md` says "P-3, the message bus, is gone with the bus", and the
requirement in force of `input-types` verifies that "the stack has no container of NATS". One requirement of
`engine-isolation`, "The runtime's container holds nothing of Duq, verified on the stack", still names it: the service
`engine` is "given ... no address of the bus" and has "no route to Postgres or NATS", and its scenario resolves the
name `nats`, which no service of the stack bears. The requirement was written while the broker existed, and the change
that removed the broker did not modify it.

## What Changes

- The requirement of `engine-isolation` is stated without the bus and without NATS; every other word of it and of its
  scenario stays. Its scenario resolves the two names the stack has, `duq` and `postgres`.
- Nothing of the code, of `deploy/compose.yaml` or of the tests changes: they hold no broker already.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `engine-isolation`: the requirement "The runtime's container holds nothing of Duq, verified on the stack" no longer
  names a broker.

## Impact

- `openspec/specs/engine-isolation/spec.md`, through the archive of this change.
- Nothing is stored. No dependency, process, table or mechanism is added.

## Deliberately absent

- The Purpose of `test-pyramid` names NATS, and the Purposes of `engine-isolation`, `foundation` and `node-link` name
  the bus. OpenSpec 2.4.1 gives a change no way to alter the Purpose of a spec that exists: the archive ignores a
  `## Purpose` of a delta ("delta Purpose ignored; <spec> already has one. Edit <file> directly to change it."), and
  this repository does not edit `openspec/specs/` by hand. They stay as they are.
