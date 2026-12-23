## MODIFIED Requirements

### Requirement: A turn waits for the engine's service
A stopped or unreachable engine service SHALL NOT fail a turn. When the service does not serve for
`DUQ_ENGINE_DOWN_AFTER` seconds, the core SHALL send `Parts.EngineDown` to the owner once per turn and append
`engine.awaited` (`{}` or `{"error":"<text>"}`), and keep waiting until it serves. The owner SHALL receive the answer
once and no `Turn failed`.

#### Scenario: A deployment during a turn does not fail it
- **GIVEN** the production installation with an engine that has a runtime, and the owner's message the engine is
  working on
- **WHEN** `docker compose restart engine` is run
- **THEN** the owner receives the answer to that message, once, no `EngineDown` notice, and no `Turn failed`
- **AND** the journal holds one `turn.started` and one `turn.finished` without an error for that turn

#### Scenario: A message sent while the runtime's service is stopped is answered when it starts
- **GIVEN** the production installation with an engine that has a runtime
- **WHEN** `docker compose stop engine` is run, the owner sends `hello`, 30 seconds pass, and `docker compose start engine` is run
- **THEN** after 30 seconds the owner receives the `EngineDown` notice, and after `start engine` the answer to `hello` once

#### Scenario: Pipeline: A step cut by the stop of the engine's service is taken again
- **GIVEN** an agent whose engine answers `first` in the session `kept` and ends the first step of `second` with
  `engine.ErrUnreachable`
- **WHEN** the owner sends `first` and then `second`
- **THEN** the engine is called three times, the third time with an empty session and the messages of both turns
- **AND** the owner is sent the two answers and nothing else, and the journal holds one `turn.started` for each
  message and no `turn.finished` with an error

#### Scenario: Pipeline: A step waits until the engine's service serves
- **GIVEN** the client of the engine over gRPC whose first connection is refused, and a served engine behind the
  next one
- **WHEN** a step is made
- **THEN** it returns the reply of the served engine

#### Scenario: Pipeline: The stop of the engine's service during a step cuts the step
- **GIVEN** the client of the engine over gRPC, and a served engine working on its step
- **WHEN** the server is stopped
- **THEN** the step fails with `engine.ErrUnreachable`

#### Scenario: Pipeline: A serving service does not call Waiting and runs one health check before the stream
- **GIVEN** a gRPC engine client with a serving health and engine server
- **WHEN** `Step` is called
- **THEN** `Waiting` is not called and one health check precedes the stream

#### Scenario: Pipeline: A service starting within the bound replies without calling Waiting
- **GIVEN** a gRPC engine client with `downAfter` of 30 seconds and a fake clock, and a server that starts after 10 seconds
- **WHEN** `Step` is called
- **THEN** it returns the reply and `Waiting` is not called

#### Scenario: Pipeline: A service starting after the bound calls Waiting once and then replies
- **GIVEN** a gRPC engine client with `downAfter` of 30 seconds and a fake clock, and a server that starts after 1 hour
- **WHEN** `Step` is called
- **THEN** `Waiting` is called once after 30 seconds, and `Step` returns the reply once the server starts

#### Scenario: Pipeline: Context cancellation while waiting returns the context error without calling Waiting
- **GIVEN** a gRPC engine client waiting for an unstarted server
- **WHEN** the step context is cancelled before the bound
- **THEN** `Step` returns the context error and `Waiting` is not called

#### Scenario: Pipeline: Multiple Waiting calls in one turn send EngineDown once
- **GIVEN** an agent with `EngineDown` set and an engine that calls `Waiting` twice in one turn
- **WHEN** the owner sends `one`
- **THEN** the owner is sent `EngineDown` once followed by the answer, and the journal holds one `engine.awaited` `{}`

#### Scenario: Pipeline: A failed EngineDown send records its error and continues the turn
- **GIVEN** an agent whose channel fails the send of `EngineDown` and succeeds afterwards
- **WHEN** the engine calls `Waiting` and then replies
- **THEN** the journal holds `engine.awaited` with `{"error":"..."}` and the turn delivers the answer

#### Scenario: Pipeline: A journal with engine.awaited is read cleanly on start
- **GIVEN** a journal holding an `engine.awaited` event
- **WHEN** an agent starts on that journal
- **THEN** `Start` succeeds
