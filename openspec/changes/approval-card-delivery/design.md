# Design

## Context

See `proposal.md`. `takeCallback` returns the error of `AnswerCallbackQuery`, and `Receive` confirms an update only
after `take` returns nil. `SendApproval` sends `approvalCard(card)` in one `SendMessage`. `ResolveApproval` already
treats one named refusal of Telegram, `message is not modified`, as success (`notModified`).

## Goals / Non-Goals

**Goals:** the two defects are fixed where they originate, inside `internal/channel/telegram/approval.go`; the port
`channel.Approvals` and `internal/agent` do not change.

**Non-Goals:** any change of the approval lifecycle, of the events or of the card's look.

## Decisions

### D-1. A refusal of an acknowledgement as too old is success

`takeCallback` returns nil when `AnswerCallbackQuery` fails with a `*telegoapi.Error` of code `400` whose description,
lower-cased, contains `query is too old`: the function `tooOld(err)`, written beside `notModified` and in its form. The
acknowledgement only stops the spinner on the button; the press itself is already in the journal when it is sent. The
Bot API gives this refusal no code of its own, so the description is the only mark
(`Bad Request: query is too old and response timeout expired or query ID is invalid`, the text of the Bot API server).

Rejected: ignoring every failure of the acknowledgement — it would hide a failing network and a wrong token.
Rejected: acknowledging before `accept` — a press the core did not keep would look taken to the owner.

### D-2. A card is cut by `split`

`SendApproval` sends each part of `split(approvalCard(card), messageLimit)` with `SendMessage`, in order, and gives the
inline keyboard to the last part only; it returns the identifier of the last message sent. `messageLimit = 4096` is a
constant beside `richLimit`, with the link to `https://core.telegram.org/bots/api#sendmessage` (`1-4096 characters after
entities parsing`). `split` already cuts the `pre` entity of the arguments into one entity per part. A card that fits
is sent exactly as today: one message with the buttons.

Rejected: `sendRichMessage` with its limit of 32768 — a larger limit is still a limit, and the defect stays.

## Risks / Trade-offs

- [A send fails after some parts were sent] → `SendApproval` fails, `approval.shown` is not written, and the next start
  sends the whole card again; the parts sent before stay in the chat without buttons. Nothing is stored about parts.
- [Telegram changes the text of the refusal] → the press is in the journal, but `Receive` fails as it does today; the
  scenario of D-1 pins the text the code matches.
