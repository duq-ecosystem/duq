## MODIFIED Requirements

### Requirement: The port engine.Engine
`engine.Engine` SHALL offer `Step(ctx, req) (Reply, error)` and `Close() error`; the caller never runs two steps at once and none after `Close`. The port names `ErrSignedOut`, `ErrNoText`, `ErrCutOff`, `ErrRefused`, `ErrTimeout`, `ErrNoUsage`, `ErrUnreachable`, and `ErrMediaUnsupported` (`errors.Is`). When `native` sends image/media parts and the provider answers HTTP `400`, `415`, or `422`, the returned error SHALL match `errors.Is(err, ErrMediaUnsupported)` while keeping its refusal text.

#### Scenario: Pipeline: A step that outlasts its time limit is the timeout
- **GIVEN** an adapter with a time limit of one second on the fake clock, whose provider never answers
- **WHEN** a step runs and the second passes
- **THEN** it returns an error that is `engine.ErrTimeout` to `errors.Is`

#### Scenario: Pipeline: Native engine marks HTTP 400 or 422 media rejections as ErrMediaUnsupported
- **GIVEN** the `native` engine sending image or PDF content parts to a provider that answers HTTP `400`, `415`, or `422` (and a control text-only `400` request plus a media `500` request)
- **WHEN** `Step` runs for each case
- **THEN** media `400`/`415`/`422` errors match `errors.Is(err, engine.ErrMediaUnsupported)` while keeping `"the model provider answered <status>: <message>"`, whereas text-only `400` and media `500` errors do not match `engine.ErrMediaUnsupported`
