## ADDED Requirements

### Requirement: The Antigravity engine gives the runtime no request it would cut
The adapter SHALL give the runtime no `session/prompt` whose texts together exceed 191,589 bytes, the most the
Antigravity CLI was measured to pass to the model with nothing cut. A prompt above that SHALL be given to the one
session as several requests in order: its texts joined and cut at a character's boundary, every request but the last
ending with the adapter's note that the message goes on. The adapter SHALL leave nothing of the prompt out.

#### Scenario: The latest message reaches the model in a fresh session of a long conversation
- **GIVEN** a running core with the engine `antigravity`, a conversation under `DUQ_CONTEXT_LIMIT` whose prompt in a
  fresh session is larger than 191,589 bytes, and a runtime that does not have the session the journal names
- **WHEN** the owner sends `Repeat the word plover.`
- **THEN** the answer contains `plover`
- **AND** the events of that turn hold no `context.compacted`

#### Scenario: Pipeline: A prompt at the bound is one request and a byte more makes two
- **GIVEN** a prompt of three texts that are 191,589 bytes together, and the same prompt with one byte more in its
  last text
- **WHEN** the adapter makes the requests of each
- **THEN** the first is one request of the three texts as three blocks
- **AND** the second is two requests of one block each: the first is 191,589 bytes and ends with the note, the
  second is the rest

#### Scenario: Pipeline: The pieces of a prompt are its text whole
- **GIVEN** a prompt of 400,000 bytes in which a character of three bytes lies across the place of the first cut
- **WHEN** the adapter makes its requests
- **THEN** no request is above 191,589 bytes, each is valid UTF-8, every one but the last ends with the note
- **AND** the requests without their notes, joined, are the texts of the prompt joined

#### Scenario: Pipeline: A prompt above the bound reaches the session as requests in order
- **GIVEN** a step without a session whose prompt makes three requests
- **WHEN** the adapter runs the step
- **THEN** the runtime receives one `session/new` and three `session/prompt` of that session, in the order of the
  requests, each after the answer to the one before

### Requirement: A request that only carries the context gives the step nothing but the context
Of every request of a prompt but the last, the adapter SHALL give no chunk to the step's watcher, SHALL answer every
permission request `reject once`, and SHALL drop the answer and its usage. Such a request SHALL fail the step as a
prompt does: on a refusal, a cut answer, an answer without usage, an error of the runtime. The step's reply SHALL be
the text and the usage of the last request.

#### Scenario: Pipeline: A request that only carries the context writes nothing and runs no tool
- **GIVEN** a step that offers the tool `read_note` and whose prompt makes two requests, and a runtime that answers
  the first with the chunk `OK` after asking permission for `mcp_duq_read_note`, and the second with the chunk
  `done` and a usage of 50,000 input tokens
- **WHEN** the adapter runs the step
- **THEN** the permission request is answered with the option of the kind `reject_once` and the tool is not called
- **AND** the watcher is given `done` and never `OK`, and the reply is the text `done` with 50,000 input tokens

#### Scenario: Pipeline: A carrying request that fails fails the step
- **GIVEN** a step whose prompt makes two requests, and a runtime that ends the first without usage
- **WHEN** the adapter runs the step
- **THEN** the step fails with `engine.ErrNoUsage`, and the runtime receives no second `session/prompt`
