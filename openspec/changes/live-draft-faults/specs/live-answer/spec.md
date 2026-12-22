## ADDED Requirements

### Requirement: A draft shows no block that has only its marker
While the last line of the answer written so far, outside a fenced code block, holds only the markers of a list
item, a heading or a quotation and no text, the Telegram channel SHALL leave that line out of the draft, as it
leaves out a formatting mark that ends the answer. The draft SHALL show the rest; with nothing left, the thinking
alone, or the "Thinking…" placeholder. The final message SHALL be unchanged.

#### Scenario: A list is shown while it is written
- **GIVEN** a running core with the engine `native`
- **WHEN** the owner sends `Give me a numbered list of three fruits, each in bold.` five times
- **THEN** no turn fails, and each final message is the numbered list of three bold fruits

#### Scenario: Pipeline: A list item that has only its marker is left out of the draft
- **WHEN** the answer written so far is `1. **Apple**\n2. **`
- **THEN** the draft's answer is `1. **Apple**`

#### Scenario: Pipeline: A draft of a marker alone is the thinking
- **WHEN** the draft has the reasoning `Plan` and the answer `- `, then no reasoning and the answer `1.`
- **THEN** the first draft's Markdown is `<tg-thinking>Plan</tg-thinking>`, and the second is the "Thinking…"
  placeholder
