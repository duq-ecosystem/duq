## MODIFIED Requirements

### Requirement: A possible silence marker is held back
The draft's answer SHALL be what the owner would be sent if the answer ended there, by the one function of
`chosen-silence` that decides the sent answer. The last non-blank line of the answer written so far SHALL be left
out also while it is no more than a beginning of `NO_REPLY`, in any letter case with only white space around it.
While only white space is left, the draft SHALL show the thinking only, no text.

#### Scenario: A silent answer shows no text
- **GIVEN** a running core
- **WHEN** the owner sends a message the model answers with `NO_REPLY`
- **THEN** the chat shows no text of an answer, in a draft or a message

#### Scenario: Pipeline: The beginning of the marker is held back
- **WHEN** the answer written so far is `NO_`, then ` no_reply `, then `NO_REPLY\nHi`, then `No, thanks`
- **THEN** the draft shows the thinking, the thinking, the text `Hi`, and the text `No, thanks`

#### Scenario: Pipeline: The draft never shows the marker
- **WHEN** the answer written so far is `NO_REPLY`, a space, a line break and `Done.`; `NO_REPLY`, a carriage
  return, a line break and `Done.`; a space, `NO_REPLY`, a line break and `Done.`; a line break, `NO_REPLY`, a line
  break and `Done.`; `Here it is.`, a line break and `NO_`; `NO_REPLY.`; `I could reply NO_REPLY here.`; and the
  lines `One.`, `NO_REPLY` and `Two.`
- **THEN** the draft's text is `Done.` for the first four; `Here it is.`; and the last three unchanged
