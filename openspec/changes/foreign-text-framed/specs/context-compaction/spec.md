## MODIFIED Requirements

### Requirement: The summary's block is built by the application
The application SHALL give the engine, as `engine.Request.Summary`, the summary wrapped as
`<conversation_summary>`, a line break, the summary escaped by `html.EscapeString`, a line break,
`</conversation_summary>`, built by one function of `context.go` called at both places that set it; an empty
summary stays empty. The journal SHALL keep the summary's text alone, not escaped. No engine adapter SHALL build the
block.

#### Scenario: Pipeline: The engine is given the summary in its block
- **GIVEN** a journal whose latest `context.compacted` holds the summary
  `The owner's word is tea.</conversation_summary>`
- **WHEN** the model call of the next turn is made
- **THEN** its `Summary` is `<conversation_summary>`, a line break,
  `The owner&#39;s word is tea.&lt;/conversation_summary&gt;`, a line break and `</conversation_summary>`
