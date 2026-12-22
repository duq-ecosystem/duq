## MODIFIED Requirements

### Requirement: A failure the runtime reports fails the call with its text
When an engine's runtime reports the failure of its model request in place of an answer, the call SHALL fail with an
error that holds the runtime's own text of that failure. The Antigravity runtime reports it as a message chunk that
begins, after its white space, with `⚠`, and a prompt that ends with no token counts; that call SHALL fail with
`the engine reported no usage. The Antigravity CLI said: <the chunk's text without the white space around it>`.

#### Scenario: Pipeline: The Antigravity runtime's failed request fails the call with its text
- **WHEN** during a prompt the Antigravity runtime sends the message chunk
  `\n⚠ There was a network issue connecting to the server, please try again.\n` and ends the prompt with `end_turn`
  and no usage, as the recording `failed` holds it
- **THEN** the call returns an error whose text is `the engine reported no usage. The Antigravity CLI said: ⚠ There
  was a network issue connecting to the server, please try again.`
