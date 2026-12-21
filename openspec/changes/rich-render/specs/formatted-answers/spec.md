## MODIFIED Requirements

### Requirement: Formatting reaches Telegram as formatting
Every text Duq sends to Telegram (an answer, a greeting, a `Turn failed: ` message, a fixed reply) SHALL be read as
Markdown (CommonMark with GitHub's tables, strikethrough, task lists and bare links) and sent with `sendRichMessage`
as blocks made from the Markdown itself: a code block and a table a pre-formatted block, a quotation a quotation
block, every other text paragraphs whose marks are the rich text of their kind. The characters that write a mark
SHALL NOT appear in the message.

#### Scenario: The greeting's bold item shows no asterisks
- **WHEN** Duq's answer is `- **Talk to me in Telegram**: write in plain text and I answer.`
- **THEN** the owner reads `• Talk to me in Telegram: write in plain text and I answer.` with `Talk to me in Telegram`
  bold, and the message holds no `*`
