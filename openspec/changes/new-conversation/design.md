# Design

## Context

Builds on `telegram-text-turn`: the tables `turns` and `sessions`, the runner of `internal/turns`, the polling loop of
`internal/telegram`, the Telegram double and the engine double. Scenario names refer to the spec delta of this change.

## Decisions

### D-1 `/new` is a turn the core finishes itself

`/new` is accepted and stored by the unchanged intake: a row of `turns` in state `queued`. Order with the other
messages of the chat therefore needs nothing new.

`Runner.dispatch` in `internal/turns/turns.go`, inside its transaction, after it has selected the oldest queued turn
of a chat that has no running turn: when the turn's text equals the constant `newConversation = "/new"`, it runs

```sql
DELETE FROM sessions WHERE chat_id = $1;
UPDATE turns SET state = 'finished', answer = 'New conversation started.' WHERE update_id = $2;
```

and sends no command. After the transaction `dispatch` calls `advance` for the chat again, which delivers the answer
and dispatches the next queued turn. The answer text is a constant next to `newConversation`.

No state is added: the turn goes `queued` → `finished` → `delivered`. A crash between the transaction and the
delivery is covered by the existing delivery of finished turns at start.

### D-2 Command registration

`telegram.Client.Poll` gets one step before its loop asks for updates: `SetMyCommands` of telego with the one command
(constants in `internal/telegram`). It runs inside the existing retry loop of `Poll`, under the same
`cenkalti/backoff` pause as a failed `getUpdates`: on an error the client logs
`telegram command registration failed` and the loop repeats the step; `getUpdates` is first called after it
succeeded. No timer is added; the existing library pause is reused (design D-12 of `telegram-text-turn`).

A message sent while registration is failing waits at Telegram and is answered after it; that is the same behaviour
as a failing `getUpdates`.

### D-3 Telegram double

`setMyCommands` is added to the double: it records the decoded `telego.SetMyCommandsParams` of every successful call
(`Commands() [][]telego.BotCommand`) and has `FailNextSetMyCommands(status int)`, built like the existing
`failNext` of `getUpdates`.

### D-4 Tests

In `test/e2e/new_conversation_test.go`, on the existing `world` helpers, one test per scenario. "New conversation
starts while the node is away" starts only the core. None goes through a new engine behaviour, so the conformance
suite is unchanged.

### D-5 Documents

`docs/capabilities.md`: `new-conversation` is order 2 ("Starts a new conversation with `/new`; Duq no longer sees the
earlier messages"), `task-board` becomes order 3. `README.md`: one sentence about `/new` where the bot is described.

## Risks / Trade-offs

- A long conversation is compacted by the runtime, not by us; what the runtime keeps is its decision. The owner's
  remedy is `/new`. Facts that must outlive a conversation belong to `long-term-memory`.
- `/new` typed with other text (`/new please`) goes to the model. Chosen over guessing intent.

## Migration Plan

Push; the pipeline deploys. On production the owner sends a message, then `/new`, then asks what the previous message
was (task 3.2).
