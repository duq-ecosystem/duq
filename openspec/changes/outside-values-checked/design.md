## Context

`native.readStream` folds the chunks of the provider's stream into one message; `mergeToolCalls` folds the pieces of
its tool calls, each of which names its call by `index`.

`mcp.Client.handler` builds the SDK's handler of a session's sign-in and gives it the kept grant, `OAuth.Grant`, as a
token source (`source`); `keeping.Token` reads the grant kept last inside `Grants.Renew` when the token has expired.
Both unmarshalled the JSON into `grant`, whose `Token` is a pointer.

## What the documentation says of `index`

- OpenAI, the guide of function calling, the section of streaming
  (<https://developers.openai.com/api/docs/guides/function-calling>): of the field `index`,
  "Identifies which function call the delta is for". Its example gathers the pieces in a map keyed by `index`, and its printed stream of one call names
  `"index": 0` in every piece.
- OpenAI, the reference of the streamed chunk
  (<https://developers.openai.com/api/reference/resources/chat/subresources/completions/streaming-events>):
  `tool_calls: optional array of object { index, id, function, type }`, `index: integer`, with no description.
- DeepSeek, the provider the `native` adapter is configured for by default (`DUQ_ENGINE_URL=https://api.deepseek.com`),
  the reference of the chat completion (<https://api-docs.deepseek.com/api/create-chat-completion>): `index integer
  required`, with no description; of the array: "The first chunk of each tool call carries the `id`, `type` and
  `function` fields; subsequent chunks only carry the function arguments."

No page says that a first index may be other than 0 or that indexes may leave a gap, and none says in words that they
are consecutive from 0: the documentation calls `index` what identifies a call within the message and shows 0 for
the first. The check of D-1 therefore rests on the documentation's one example and on what the adapter did with a
gap before this change, which was never a working answer: a skipped index became a call with no `id` and no name,
answered to the provider as a tool message with an empty `tool_call_id`. The production scenario of the spec delta
shows the indexes of the provider in use.

## Structure

No package, port, table, variable or library is added.

| Name | What changes | Decision |
|---|---|---|
| `native.mergeToolCalls` | An index is one of the calls held or the next free one; the growing loop is one append | D-1 |
| `mcp.keptGrant` | New: the one reader of a kept grant, which refuses one without a token | D-2 |
| `mcp.Client.handler`, `mcp.keeping.Token` | Read the kept grant by `keptGrant` | D-2 |

`internal/engine/native` and `internal/connectors/mcp` import nothing new.

## Decisions

- **D-1 An index is checked where it is read.** For a piece with the index `i` and a message of `n` calls: `i < n`
  adds to the call `i`; `i == n` begins a call; any other `i` is the error
  `the model provider sent tool call index <i> after <n> calls`, which fails the step as every error of the stream
  does. The negative index has no text of its own.

  *Rejected:* a bound on the number of calls beside the growing loop: a guard over a number used as a length, and a
  limit nobody named. *Rejected:* a map keyed by the index, as the guide's example: the order of the calls would
  then be decided by a sort, and a call nobody began would still have no name.

- **D-2 One reader of a kept grant.** `keptGrant` unmarshals the JSON and returns `the kept sign-in has no token`
  for a grant whose token is absent. In `handler` the error is returned before the session, so it is the error of
  the call and not a `connectors.Failure`. In `keeping.Token` it is returned by the function given to `Grants.Renew`
  before the token endpoint is asked, so it is wrapped as `own`, as an error of the store is there: Duq's own
  (`connector-error-kinds`, D-5). `source` is not changed: a grant that reaches it has a token.

  *Rejected:* a check of `g.Token` in `source`: the renewal would still read the grant unchecked, and one damage
  would stay two outcomes.

## Risks

- A provider whose first tool call index is not 0, or whose indexes leave a gap, now fails the step with the text of
  D-1 where it was answered by a tool message without an `id` before. The documentation shows no such stream; the
  production scenario shows the provider in use.
