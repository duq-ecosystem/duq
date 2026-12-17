## Why

The project owner decided that Duq on the engine `claude` answers on Claude Opus by default. The table of models
(`A-22`) names `claude-sonnet-5-5` for the level `default` of `claude`.

## What Changes

- In `internal/models/models.json` the level `default` of the engine adapter `claude` names `claude-opus-5-5` in place
  of `claude-sonnet-5-5`.

## What is stored

Nothing.

## What is deliberately absent

- No other entry of the table changes: `cheap` of `claude` stays `claude-haiku-5-5`, `strong` of `claude` stays
  `claude-opus-5-5`, and the models of `antigravity` and `native` stay as they are.
- No test pins the model of one adapter: a test never names a specific adapter.
- No change of `internal/version/VERSION`.

## Capabilities

### Modified Capabilities

- `architecture`: the model of the level `default` of `claude` is `claude-opus-5-5`.

## Impact

- `internal/models/models.json`.
- `docs/capabilities.md`: the row of `claude-default-opus`.
