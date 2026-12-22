## ADDED Requirements

### Requirement: A text with choices is one message
Telegram SHALL send a text with choices as one message, by one `sendRichMessage` of the text, Markdown with its line
breaks made hard as an answer's are, with the row of buttons under it. A text that fits the message SHALL be shown
whole.

#### Scenario: The owner reads the engines offered in one message
- **GIVEN** the production installation after the deployment of this change
- **WHEN** the owner sends `/engine`
- **THEN** the owner receives one message that names the running engine, with one button per other engine under it,
  and pressing a button switches the engine

### Requirement: A text with choices that does not fit is cut with a mark
A text with choices that does not fit its message SHALL be shown from its beginning up to what the message holds
within 32768 UTF-16 code units, never cut inside a surrogate pair, and SHALL end with the paragraph `Text cut to fit
one message; characters not shown: <n>`, the characters of the Markdown after the cut. The cut SHALL be the one an
approval card's arguments are cut by.

#### Scenario: Pipeline: A text with choices that does not fit is one message that says how much is not shown
- **GIVEN** a Telegram channel talking to a transport of the test, and a text of 40 lines of 1000 letters `a`, each
  ended by a line break, 40118 characters once its line breaks are made hard
- **WHEN** `SendChoices` is called with that text and the choice `engine:claude` labelled `claude`
- **THEN** it posts one `sendRichMessage` whose Markdown is the first 32710 characters of the text with its hard
  line breaks, a paragraph break and `Text cut to fit one message; characters not shown: 7408`, with the button
  `claude` (`ch:engine:claude`) under it

#### Scenario: Pipeline: A cut of a text with choices never falls inside a surrogate pair
- **GIVEN** a text of the letter `a` and 20000 characters `🗑`, two UTF-16 code units each
- **WHEN** `SendChoices` is called with that text
- **THEN** it posts one `sendRichMessage` whose Markdown is `a`, the first 16354 characters `🗑`, a paragraph break
  and `Text cut to fit one message; characters not shown: 3646`
