## Context

A turn today ends in one of two ways: the model's answer is sent, or the failure is sent as `Turn failed: <cause>`.
`deliver` in `internal/agent/agent.go` sends `turn.text()` and appends `answer.delivered`; an engine that returns no
text fails the turn with `engine.ErrNoText` in every adapter (`native`, `claude`, `antigravity`). The Telegram adapter
already hands every private text to the agent, `/start` included.

Two open-source agents let the model stay silent with a reserved word:

- OpenClaw, `NO_REPLY`. Documentation: <https://docs.openclaw.ai/concepts/messages> ("Silent replies"). Code:
  `src/auto-reply/tokens.ts` (`isSilentReplyText`: the trimmed text, upper-cased, equals `NO_REPLY`),
  `src/auto-reply/reply/mixed-silent-reply-tokens.ts` (a leading `NO_REPLY\n`, any case, is removed and the rest
  delivered unchanged), `src/agents/agent-run-terminal-reply.ts` (`prepareAgentRunReplyText`: whole marker is
  silence; else the leading line; else the trailing line `/[\r\n]\s*NO_REPLY\s*$/iu` is removed). Its system prompt
  (`src/agents/system-prompt.ts`, "## Silent Replies"): reply with exactly `NO_REPLY`, uppercase, no Markdown,
  punctuation, quotes or other text; only a reply that is entirely `NO_REPLY` is silent. The documentation adds:
  punctuated tokens and tokens on the same line as prose are visible text; a truncated response is not silence; an
  empty final is not silence; user text is never treated as a silence instruction.
- Hermes Agent, `[SILENT]` (<https://github.com/NousResearch/hermes-agent>, `gateway/response_filters.py`): a
  completed reply that is exactly a marker is silence, a blank reply is the empty-response failure, a marker on its own
  last line after an answer is removed, a marker inside a line is delivered. It also accepts `SILENT`, `NO_REPLY`,
  `NO REPLY`, Chinese translations, punctuated and damaged forms.

Both agree on the core: only a whole answer that is the marker is silence, an empty answer is a failure, a trailing
marker line is dropped from a real answer, and a marker inside prose is text.

## Goals / Non-Goals

**Goals:** the model decides, per input, whether the owner gets a message; the journal records that decision once;
later turns see it; a failure is still reported; an empty answer is still a failure.

**Non-Goals:** filtering inputs before the model; Hermes' extra marker forms; silence of the compaction call or of the
stranger's reply; any change outside `internal/agent`.

## Decisions

### D-1. The marker: `NO_REPLY`, OpenClaw's rule

`internal/agent/silence.go` declares `const silence = "NO_REPLY"`, the one source of the marker. OpenClaw's word and
rule are taken because the owner named OpenClaw's whole-answer rule, and because Hermes' extra forms repair the
model's mistakes after the fact, which `AGENTS.md` forbids (no layer over a defect). The function
`shown(answer string) (text string, sent bool)` follows `prepareAgentRunReplyText`, in this order:

1. The answer with its surrounding white space removed (`strings.TrimSpace`) equals the marker ignoring letter case
   (`strings.EqualFold`): silence, `("", false)`.
2. The answer starts with the marker in any letter case followed directly by `\n`: that first line is removed and the
   rest is sent unchanged, even when the rest is the marker again.
3. Otherwise a last line that is the marker in any case, with white space around it, is removed together with the line
   break before it (`regexp` `[\r\n]\s*(?i:NO_REPLY)\s*$`, built from the constant with `regexp.QuoteMeta`); the
   answer before it is sent. Without such a line the answer is sent as the model wrote it.

A marker with punctuation (`NO_REPLY.`), quotes, Markdown (`` `NO_REPLY` ``) or other text on its line is text the
owner receives. White space is what Go's `strings.TrimSpace` and RE2's `\s` read as white space; OpenClaw's JavaScript
reads a few rare Unicode space characters differently, which this rule does not copy.

### D-2. The system text names the marker from the constant

`system.md` gains, after its present text, the instructions taken from OpenClaw's prompt: every input reaches the model,
commands of the messenger included; when an input needs no answer, the model may reply with exactly the marker, with
no Markdown, punctuation, quotes or other text, and its owner then gets no message; only a reply that is entirely the
marker is silent; the choice is the model's for every input, and it may still write when it sees fit. `system.md`
writes the marker as `%[1]s`, and `system()` in `agent.go` returns `fmt.Sprintf(systemText, silence)`, so the text the
model reads and the check that reads its answer share the constant.

### D-3. The journal: `answer.withheld` in place of `answer.delivered`

`events.go` adds `answerWithheld = "answer.withheld"`, data `{}`. `deliver` asks `turn.text()`, which now returns the
text and whether anything is sent: a failed turn is `Turn failed: <cause>` and sent; an answered turn is `shown` of its
answer. When nothing is sent, `deliver` sends nothing, appends `answer.withheld` and logs `answer withheld` with the
request id. When the channel of the turn is not run by the core, the turn fails as before, silent or not. Folding
`answer.withheld` closes the turn as `answer.delivered` does. A silent turn thus leaves `input.received`,
`turn.started`, `model.replied`, `turn.finished`, `answer.withheld`. A core that stops between `turn.finished` and
`answer.withheld` decides again from the journal on its next start and appends `answer.withheld` then.

### D-4. The context keeps the model's marker

The context of later calls is assembled as before: the model message of every `model.replied`, so a silent turn shows
the owner's input followed by the model's reply `NO_REPLY`, which the system text explains. The engine session of a
silent turn is kept, as for any answered turn; only a failed turn ends it. The compaction call gets the same system text
and the same messages, so its summary reads silent turns the same way; its instruction does not change. Nothing of the
marker is stored twice: `answer.withheld` holds no text.

### D-5. The engine adapters need no change

The marker is a non-empty text: `native` returns `choices[0].message.content`, `claude` the `result` of its result line,
`antigravity` the collected message chunks, each as `dialog.Message` text. Each fails only on an empty text
(`ErrNoText`), a cut-off (`ErrCutOff`) or a refusal; a truncated `NO_REPLY` is therefore `ErrCutOff`, a failure, as in
OpenClaw. A whitespace-only answer is not the marker and is sent as before.

## Risks / Trade-offs

- [The model stays silent when the owner wanted an answer] → the choice is the model's by the owner's decision; the
  owner sees it at once and can ask again; the model sees its own `NO_REPLY` in the context.
- [The model writes the marker in a form the rule does not read, such as `NO_REPLY.`] → the owner receives that
  text, as in OpenClaw; the system text asks for the bare marker.
- [The greeting of a version may be answered with the marker] → that is the model's choice too; the version is still
  recorded as greeted by its `input.received`.
