## Context

`Manager.finish` stops a connection at a required header that waits for a value and returns the text
`<title> needs a key: <description>. The owner sends: /key <name> <key>`. `/key` is answered by the core past the
journal (`internal/agent/connect.go`) and calls `Manager.Key`, which keeps the value under `connector/<name>` and
goes on. The agent already sends the owner messages of its own outside a turn (`Agent.Tell`, the approval cards).

Telegram's Bot API has the mechanism for a question: a message sent with `reply_markup: {"force_reply": true}` opens
the reply to it in the owner's client; the owner's answer arrives with `reply_to_message`, the message it answers;
`deleteMessage` removes an incoming message of a private chat for 48 hours after it was sent.

## Goals / Non-Goals

**Goals:** no command to type; the key reaches neither the model nor the journal; the question survives a restart.

**Non-Goals:** see the proposal.

## Decisions

### D-1. The port

`internal/channel` gains the interface `Questions`:

- `Ask(ctx, address, text string) (messageID string, err error)` sends the text as a message that waits for a reply;
- `Forget(ctx, address, messageID string) error` removes a message of the conversation.

`Inbound` gains `ReplyTo string`, the identifier of the message an inbound message answers, empty when it answers
none. The agent requires `Questions` of the default channel at its start, as it requires `Approvals`.

The Telegram adapter sends `Ask` with `force_reply` and the placeholder `The key`, fills `ReplyTo` from
`reply_to_message.message_id`, and `Forget` calls `deleteMessage`.

### D-2. The question of a connector

`Manager` is given `ask func(ctx, text string) (id string, err error)`, bound by `cmd/duq` to the agent's question to
the owner in the default channel. Where a connection stops at a value, `Manager` asks
`<title> needs a key: <description> Answer this message with the key.`, keeps the returned identifier as the
connector's `asked`, and returns to the caller — the model, or the command —
`<title> needs a key: <description> Duq asked the owner for it; the owner answers Duq's message with the key.`.

`Store` gains `SetAsked(ctx, name, id string) error`; `Connector` gains `Asked string`. Connecting and removing clear
it.

### D-3. The answer

An inbound message of the owner whose `ReplyTo` is the `asked` of a connector is the key: the agent appends nothing
to the journal, calls `Manager.Key(name, text)`, calls `Forget` for the owner's message, and tells the owner the text
`Key` returns. `Key` is unchanged in what it keeps; when the connector waits for another value it asks the next
question (D-2). A message that answers any other message is an ordinary input.

`Manager.Answer(ctx, replyTo string) (name string, ok bool, err error)` finds the connector by `asked`.

### D-4. Tests

Unit tests of the manager and the agent with the in-memory stores and a channel of the test package that records
`Ask` and `Forget`; the contract suite of the store with `asked`. The Telegram calls are verified on the production
installation (`A-14`).

## Risks / Trade-offs

- The owner writes the key as a new message instead of an answer → it reaches the model as an ordinary input; the
  question says to answer it, and the messenger opens the answer by itself.
- Telegram keeps the removed message nowhere the bot can reach, but the owner's other devices may have shown it →
  accepted; the same holds for `/key`.

## Migration Plan

`000N_connector_asked.sql` adds `asked text` to `connectors`. A connector that waits for a key at the deployment has
no question; `connectors_connect` of it asks one.
