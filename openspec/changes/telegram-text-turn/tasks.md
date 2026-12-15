# Tasks

Each task is done test-first: the failing test of every scenario it names, seen failing for the right reason, then
the minimum code. Scenario names refer to the spec deltas of this change.

## 1. Contract and doubles

- [x] 1.1 Documents of design D-11 (`docs/architecture.md`, `AGENTS.md`); `.env.example` and `compose.yaml` of D-2.
- [x] 1.2 `proto/duq/node/v1/turn.proto` (D-5), generated code, `bus.EnsureTurnStream`, subject functions.
- [x] 1.3 The Telegram double and the engine double (D-9), with the recorded transcript in `testdata`.

## 2. Engine

- [x] 2.1 `internal/engine` (interface, registry) and `test/conformance` with all nine Go scenarios of "Every engine
  adapter passes one conformance suite"; then the adapter `internal/engine/agy` (D-8) until they pass.

## 3. Node

- [x] 3.1 Engine configuration — "Node reads its engine configuration" (2 scenarios).
- [x] 3.2 Turn responder, `NodeReady`, deltas, done events (D-5) — "Node publishes the progress of a turn" (1).

## 4. Core

- [x] 4.1 Configuration and migrations — "Core reads its Telegram and engine configuration" (3), "Core migrates its
  database at start" (1).
- [x] 4.2 Polling, intake, runner, delivery (D-6, D-7) — "Owner text gets an answer" (1), "Accepted updates are
  stored before they are confirmed" (2), "Only the owner's private text is served" (3), "Polling continues after a
  Telegram error" (1), "A message waits for the node" (1).
- [x] 4.3 Order and sessions — "Turns of a chat run one at a time, in order" (1), "The conversation of a chat
  continues" (3), "A lost session starts a new conversation" (1).
- [x] 4.4 Restarts and failures — "A running turn survives a core restart" (1), "A node restart fails the running
  turn" (1), "A failed turn tells the owner" (2), "The engine cannot act on the machine" (1).
- [x] 4.5 Splitting — "Long answers are split" (2).

## 5. Stack and documents

- [x] 5.1 `test/compose` with the doubles — `foundation` "Stack starts from the example configuration".
- [x] 5.2 `README.md` (D-11); status in `docs/capabilities.md`.

## 6. Production

- [ ] 6.1 Server, once: the Antigravity CLI installed and signed in for root; the new variables in the server's
  `.env`.
- [ ] 6.2 Push; the pipeline is green, including "Pipeline: tests pass without credentials" and "Pipeline:
  conformance suite runs for every adapter"; the deployment job is green.
- [ ] 6.3 "Pipeline: production answers an owner message".
