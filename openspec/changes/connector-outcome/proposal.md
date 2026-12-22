## Why

On production the owner opened the link of a sign-in to a connected MCP server, the service refused, and the core
sent the owner its own text, `<title> did not sign in: the service refused: invalid_request`, past the model. The
owner's requirement: Duq itself gets that outcome and itself answers; the raw text of the core in the chat is not
wanted. It follows the owner's earlier decision that a failure that reaches the model is shown to the model with
its reason, and the model decides.

Two defects stand behind the one message:

- The end of a sign-in whose link the owner was given — the connection, a sign-in again, a refusal, a link no
  longer good, Duq's own failure — is sent by `Agent.Tell` past the journal and past the model. Duq does not know
  that the sign-in ended, cannot explain it in the owner's language, and cannot offer the link again.
- The reason is lost on the way. The authorization server sent `error=invalid_grant` with
  `error_description=Invalid code: this code has already been used`; the callback replaces a code that RFC 6749
  §4.1.2.1 does not name by `invalid_request` and never reads the description.

## What Changes

- The end of a sign-in with a link becomes an input of a turn the core opens: a new kind of input, `notice`, kept
  in the journal like every input, addressed to the owner's account in the default channel. The model is given
  its text under the line `[notice]` and answers the owner; the answer is delivered as any answer is.
- `Agent.Tell`, the one way the core sent the owner a text past the journal, is removed: its only caller was the
  end of a sign-in. `Agent.Notify` takes its place and appends the input.
- The error of the authorization server reaches the model whole, its code and its description, from the
  callback's query and from the answer of the token endpoint, as one value, `connectors.RefusalError`. The callback no
  longer reduces a code. **BREAKING** for `The callback SHALL tell the owner only an error code of RFC 6749` of
  `connector-hardening`: what the service sent is no longer shown to the owner as the core's text at all; it is
  given to the model, quoted as the service's words.
- The page the browser gets after a refusal is `Not signed in. Return to the chat with Duq.` and repeats nothing
  the authorization server sent: Duq tells the reason in the chat.
- The text of a link nobody used states what happened, for the model:
  `"<title>" was not signed in to: the sign-in was not finished in time, and its link is no longer good.`
- In a notice every word of a server, the registry or an authorization server (the title, the names of the tools,
  a refusal's code and description, another failure's text) is quoted in Go's form, each in a frame of its own, so
  that it cannot pose as a line of Duq.
- A notice, of a success as of a failure, is cut at `DUQ_CONNECTORS_TEXT_LIMIT` bytes, the bound a server's texts
  already have: their words are cut before they are quoted, so every frame stays closed. A description of the
  callback's query, a body of the token endpoint or the names of a server's tools are otherwise as long as the
  outside makes them, and they now enter the context of every later model call.
- A notice is given in a context the core's stop does not end, so that a kept sign-in is always told.

Unchanged: the request that began a sign-in is answered with the link, or with the end of a sign-in that ended
before a link, as the result of the tool or the reply of the command; a tool's result already reaches the model.
The replies of the commands `/connect`, `/connectors` and `/key` stay the core's fixed texts: they are the commands
for debugging (`The same actions are commands of the core for debugging`). A sign-in ended by the removal of its
connector or by the core's stop gives no notice.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `connector-sign-in`: the end of a sign-in is a notice the model answers; the authorization server's error whole;
  the bound of a failed sign-in's text; the texts of a refusal and of a link no longer good; `Refuse` and the
  function the manager is given; the refusal of the token endpoint in the port `Servers`.
- `connector-hardening`: the callback's error is quoted to the model and shown to nobody as the core's text.
- `architecture`: the callback gives the error and its description unchanged and writes neither into its page.
- `input-types`: the kind `notice`; what a notice is and how the model is told of it.
- `telegram-text-turn`: the application offers `Notify` and no `Tell`.

## Requirements of open changes this change builds on

`connector-faults` and `core-survives` are implemented and merge before this change; `structure-agent`,
`structure-connectors` and `structure-core` are merged and not archived. This change is archived after all five.

| Capability | Requirement | Latest text in |
|---|---|---|
| `connector-sign-in` | `A store that fails in a sign-in is told as Duq's failure` | `connector-faults` (ADDED) |
| `connector-sign-in` | `The sign-in of the port connectors.Servers` | `structure-connectors` (ADDED) |
| `connector-sign-in` | `The sign-ins under way are one value of the manager` | `structure-connectors` (ADDED) |
| `connector-hardening` | `A sign-in ends cleanly` | `connector-faults` (MODIFIED) |
| `input-types` | `An input names its kind` | `structure-core` (MODIFIED) |
| `telegram-text-turn` | `The application is started, run and told by three methods` | `structure-agent` (ADDED) |

Every other modified requirement is written from `openspec/specs/`. The code this change is written on:
`internal/connectors/manager/signin.go` as `connector-faults` leaves it (`told`, `signIn`, `signInEnd`, `begin`,
`Dependencies.Tell`), and `internal/agent` as `core-survives` leaves it (`events.go`, `turns.go`, `tell.go`,
`intake.go`).

## Impact

Code: `internal/agent` (the kind, `Notify`, the mark, `system.md`; `tell.go` deleted), `internal/connectors`
(`RefusalError`), `internal/connectors/manager` (`signin.go`, `manager.go`), `internal/connectors/mcp` (`oauth.go`),
`internal/connectors/connectorstest` (the servers in memory end a sign-in with a given error), `internal/api`
(`public.go`), `cmd/duq/core.go`, `AGENTS.md` (the rows of `internal/agent`, `internal/connectors` and
`internal/api`).

Stored, in the table `events`, no new table and no migration:

- `input.received` with `"kind": "notice"`, the origin `notice:<random text>`, and the keys every input has:
  `channel` (the default channel), `address` (the owner's account in it), `user` (the owner), `message` (the text
  as a user message). Reason: the journal is the queue of inputs (`A-7`); a notice kept there is answered once and
  survives a restart, and the model's later calls see it in the context.
- No secret is added. A code and a description of an authorization server are kept in that row as the text of the
  notice; a token, a code of the authorization and a `state` are not.
- A sign-in under way stays in memory only, as before.

Configuration: none added. `DUQ_CONNECTORS_TEXT_LIMIT` also bounds a notice of the end of a sign-in.

Dependencies: none added, none removed.

Deliberately absent:

- No retry of a notice, no timer, no queue beside the journal: a notice the journal cannot keep is logged and
  lost, as a text the channel could not send was; a notice whose model call fails is a failed turn and is not run
  again.
- No fixed text of the core sent to the owner beside or instead of the model's answer, and no fallback to one when
  the model answers `NO_REPLY`: the choice of silence is the model's for every input (`chosen-silence`); the
  system text tells it that its owner has not seen the notice.
- No kind of input of the connectors' own: the application does not know the connectors (`A-2`); the kind is the
  core's notice, whatever it is about.
- No list of allowed error codes, no translation and no classification of a code: the model reads the code and the
  description.
- No `error_uri`: nothing shows the owner a link an authorization server names.
- No notice for a sign-in that ended before its link, for one ended by the removal of its connector, or for one
  ended by the core's stop: the first answers the request that began it, the others tell nothing, as before.
- No change of the commands `/connect`, `/connectors` and `/key`, and none of what a tool's result is.
- No new variable, table, migration, flag or dependency.
