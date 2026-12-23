## Why

`deploy/.env.example` says of `DUQ_CONNECTORS_SEARCH_LIMIT`: "1 to 100, the registry's limit of one page". The core
accepts any integer above zero (`cmd/duq/core.go`, `environment.Positive`), and so says the requirement in force,
`The configuration of external-connectors`: the variable is "refused when it is not above zero", and "a limit the
registry refuses is told at a search, as any failure of the registry is". The file promises a bound that Duq does not
keep: an owner who sets 200 reads that it is refused at the start, and it is not.

## What Changes

- The comment of `DUQ_CONNECTORS_SEARCH_LIMIT` in `deploy/.env.example` says what the requirement says: above zero,
  and a limit the registry refuses is told at a search.

The code does not change: it does what the requirement states. No requirement is added, changed or removed.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

None. No requirement changes.

## Impact

- `deploy/.env.example`, one comment line. An installation made before keeps its `.env` as it is.
- Nothing is stored. No dependency, process, table or mechanism is added.
