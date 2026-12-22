## Why

An approval card whose arguments are longer than one message is sent as several messages with the buttons under the
last. When a later message fails, the earlier ones stay in the chat without buttons and the model is told that the
card was not shown (finding F42 of the audit of 22.12: "The owner sees half a card and cannot press anything").

The parts come from the change `approval-card-delivery` (19.12), which fixed a card that Telegram refused as longer
than the 4096 characters of `sendMessage`. The project owner asked for the fix of that defect, not for its form; the
form was the change's own. Its proposal says, under what is deliberately absent:

> No shortening of the arguments on a card: the owner confirms the whole frozen call or none of it.
>
> No record of the parts of a card already sent: a card whose sending failed part-way is sent again whole at the next
> start, and the parts sent before stay in the chat without buttons.

and it left in `telegram-text-turn` the requirement `A long approval card is sent in parts`:

> A card whose arguments are longer than one rich message SHALL be sent whole as several messages, the arguments cut
> by the rule a long answer is cut by, each part a pre-formatted block, with the `Approve` and `Reject` buttons under
> the last message only.

No requirement of the owner says that the whole arguments are read before an approval: `architecture` says only
that "the card shows the tool, its description and its arguments". The owner's decision of 22.12 is the opposite of
the parts: an approval card is one message, always. A confirmation card says what will be done and has two buttons;
it is not a dump of the arguments. So a card has no parts, and the question of what becomes of the parts already
sent has no subject.

## What Changes

- A card is one message of the channel. `SendApproval` of the port `channel.Approvals` promises it; the Telegram
  adapter posts one `sendRichMessage`.
- A card whose arguments fit reads as before: the tool's name bold, its description under it, the arguments whole in
  a pre-formatted block, `Approve` and `Reject` under it.
- A card whose arguments do not fit shows their beginning, up to what the message holds, and ends with the paragraph
  `Arguments cut to fit one message; characters not shown: <n>`. The bound is `richLimit`, the limit of a rich
  message the adapter already cuts an answer by; no new number.
- The parts of a card are deleted: `approvalCard` returns one message and calls neither `cutAt` nor `cutMarkdown`,
  and the requirement `A long approval card is sent in parts` goes.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `telegram-text-turn`: what the owner reads on a card, in one message.
- `channel-choice`: `SendApproval` of the port `Approvals` sends one message.

## Requirements of open changes this change builds on

None: `approval-plain`, `ports-true` and `send-outcome` change neither `A long approval card is sent in parts` nor
`The port Approvals`. `send-outcome` gave `Send` its parts and their outcomes; a card never crossed the port in
parts and still does not.

## Impact

Code: `internal/channel/telegram/approval.go` (`SendApproval`, `approvalCard`, `paragraph`; `preformatted` goes),
the comment of `SendApproval` in `internal/channel/channel.go`.

Stored: nothing. `approval.requested` holds the whole frozen arguments as before, the approved call runs with them,
and the model's messages name them whole; only what the card shows is shorter.

Dependencies: none added, none removed.

Deliberately absent:

- No second message, file, expandable block or button that shows the rest of the arguments.
- No cut of the tool's name or of the description: a card whose name and description alone fill a message is sent
  as it is, and Telegram's refusal closes the approval (`owner-approval`, `A card that cannot be shown closes its
  approval`).
- No limit on the size of a tool's arguments, and no variable: the bound is the platform's limit of one message.
- No change of the port's values: `channel.ApprovalCard` holds the whole arguments; what fits is the adapter's to
  decide, since the limit is its platform's.
- No change of `send` and of `SendChoices`: a text with choice buttons is still sent as `Send` sends it.
