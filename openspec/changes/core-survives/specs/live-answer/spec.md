## MODIFIED Requirements

### Requirement: The thinking is cut only at Telegram's limit
A draft's Markdown SHALL never be longer than Telegram's published limit of 32768 UTF-16 code units of a rich
message's text, counted whole: the tags of the thinking element, the paragraph as it is written with its entities,
the empty line and the answer's first message. The paragraph SHALL be cut only when the draft would be longer: to
the most characters that fit, `…` the last of them, never inside an entity. When no character fits, the draft SHALL
be the answer alone.

#### Scenario: Pipeline: The thinking is cut only at Telegram's limit
- **WHEN** the latest paragraph of the reasoning and the draft's answer together make a draft longer than 32768
  units
- **THEN** the thinking element holds the paragraph's first characters, `…` the last of them, and the draft's
  Markdown has exactly 32768 units

#### Scenario: Pipeline: The thinking is left out when the answer fills the draft
- **WHEN** the draft has the reasoning `Plan` and an answer of 32768 letters `a`
- **THEN** the draft's Markdown is the answer alone

#### Scenario: Pipeline: A thought of characters written as entities stays inside the limit
- **WHEN** the latest paragraph of the reasoning is 32768 characters `&` and there is no answer
- **THEN** the draft's Markdown has at most 32768 units and ends with `…</tg-thinking>`, and every `&` in it begins
  a whole `&amp;`

### Requirement: A draft shows the answer as the final message will
The answer in a draft SHALL be the Markdown of the first message of the final answer as it would be cut if the answer
ended at that point. A formatting mark the model has opened but not yet closed SHALL NOT make a draft fail. A single
`$`, like a single `*` or `_`, is no mark: it is also the sign of a price, and a draft SHALL add none.

#### Scenario: Formatting is shown while it is written
- **GIVEN** a running core
- **WHEN** the owner sends `Give me a short list of three fruits in bold.`
- **THEN** the draft shows the finished items bold before the final message arrives, and the final message shows them
  the same way

#### Scenario: A draft with an open mark is shown
- **GIVEN** a running core
- **WHEN** the owner sends `Write three long paragraphs, each one bold as a whole.`
- **THEN** the drafts grow while a paragraph's bold mark is still open, and the turn does not fail

#### Scenario: Pipeline: A draft that names a price gains no dollar sign
- **WHEN** the answer written so far is `It costs $5`
- **THEN** the draft's Markdown is `It costs $5`

### Requirement: The drafter shows the latest report, one call at a time
While a model call runs in a channel with drafts, the engine's watcher SHALL never wait for a draft; at most one
draft call SHALL be on its way, and the next one SHALL show the latest report, skipping those between. The turns
SHALL stop the drafter once, after the model call returns and before the outcome is written: no draft call starts
after that. Its draft is `channel.Draft{Thinking, Text}`, the reasoning so far and what `silence.go` lets be shown.

#### Scenario: Pipeline: A report during a slow draft does not block the engine
- **GIVEN** a draft call that has not returned
- **WHEN** the engine's watcher is called three times
- **THEN** each call returns at once, without waiting for the draft
