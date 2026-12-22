## ADDED Requirements

### Requirement: The model reads the content of a tool's result

The result of a server's tool SHALL be one text, a line for each content in the server's order: a text, and an
embedded resource with text, is its text; an image is `[image]`; audio is `[audio]`; a resource link is
`[resource_link] <uri> <name>`; an embedded resource with binary data is `[resource] <uri>`. A result with structured
content and no content SHALL be that content's JSON on one line. Any other content, and an embedded resource with no
resource, SHALL be the server's failure.

#### Scenario: Pipeline: Every kind of content is its line

- **GIVEN** a tool whose result holds, in this order, the text `first`, an image, audio, a resource link of the
  address `file:///a` and the name `a.txt`, an embedded resource of the address `file:///b` with the text `b`, an
  embedded resource of the address `file:///c` with binary data, and the text `second`
- **WHEN** it is called
- **THEN** the result is the seven lines `first`, `[image]`, `[audio]`, `[resource_link] file:///a a.txt`, `b`,
  `[resource] file:///c`, `second`

#### Scenario: Pipeline: Structured content alone is its JSON

- **GIVEN** a tool whose result holds no content and the structured content `{"t": "<a>", "n": 1.50}`
- **WHEN** it is called
- **THEN** the result is `{"n":1.50,"t":"<a>"}`: no white space between the tokens, the members ordered by name, the
  number as the server wrote it, and `<` and `>` as they are

#### Scenario: Pipeline: A result that holds nothing is the empty text

- **GIVEN** a tool whose result holds no content and no structured content
- **WHEN** it is called
- **THEN** the result is the empty text

#### Scenario: Pipeline: Structured content beside content is not read

- **GIVEN** a tool whose result holds the text `one` and the structured content `{"a": 1}`
- **WHEN** it is called
- **THEN** the result is `one`

#### Scenario: Pipeline: An embedded resource without a resource is the server's failure

- **GIVEN** a tool whose result holds an embedded resource that holds no resource
- **WHEN** it is called
- **THEN** the call returns a failure of the kind answered with the cause
  `a tool's result holds a resource without its contents`
