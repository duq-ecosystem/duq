## MODIFIED Requirements

### Requirement: What owner-approval stores
The capability SHALL store five events in the table `events`, which `telegram-text-turn` states, and no
table of its own: an approval outlives a restart, and the journal is the one place of the conversation.
`tool.started` makes a call with no recorded outcome known after a restart. `approval.decided` of the
status `unshown` holds `error`. `input.received` of the kind `approval` holds `approval_id`, `approved` only for
`Approve`, and the empty `message` of every input. It keeps no secret.

#### Scenario: An approved call is stored as these events
- **GIVEN** a running core
- **WHEN** the model calls a tool with consequences, and the owner presses `Approve` on its card
- **THEN** the table `events` holds, of the two turns, rows whose `type` and `data` are:

```
approval.requested {"id":"<turn>-1","tool":"<tool>","description":"<card>","arguments":{...},"channel":"telegram","address":"<chat>"}
approval.shown     {"id":"<turn>-1","message_id":"<message>"}
input.received     {"kind":"approval","channel":"telegram","address":"<chat>","user":"<owner>","approval_id":"<turn>-1","approved":true,"message":{"role":"","parts":null}}
approval.decided   {"id":"<turn>-1","status":"approved"}
tool.started       {"id":"<turn>-1"}
tool.executed      {"id":"<turn>-1","content":"<result>","is_error":false}
```

#### Scenario: Pipeline: A journal written before tool.started is read as it is
- **GIVEN** a journal whose answered turn of an approval holds `approval.decided` (`"approved"`) and `tool.executed`
  and no `tool.started`
- **WHEN** the agent starts, and the owner sends a message
- **THEN** the start succeeds, and the engine's call holds `[approved tool <tool> (<arguments>): executed]` and the
  stored result for that turn

### Requirement: An approved call that fails is told to the model
When the provider returns an error, not a result, for an approved call while the core runs, the core SHALL append
`tool.executed` with `"is_error": true` and the error's text as its content, and call the model with
`[approved tool <tool> (<arguments>): error]`, a line break and that text in Go's quoted form, as for an error
result. The turn SHALL NOT fail, and the approval stays decided.

#### Scenario: Pipeline: An approved call whose provider fails is told to the model as an error
- **GIVEN** an agent with an open approval `1-1` for `delete_note` (`{"path":"old.md"}`), whose provider's `Call`
  returns the error `E`
- **WHEN** the owner presses `Approve` on `1-1`
- **THEN** the journal holds `tool.executed` with `{"id":"1-1","content":"E","is_error":true}`,
  the engine is called with `[approved tool delete_note ({"path":"old.md"}): error]`, a line break and `"E"`, and
  the owner is sent the model's answer and no `Turn failed`
