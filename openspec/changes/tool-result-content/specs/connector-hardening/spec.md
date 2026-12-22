## MODIFIED Requirements

### Requirement: What a server sends is bounded

Duq SHALL keep at most `DUQ_CONNECTORS_TOOLS_LIMIT` tools of a server and leave out a tool whose description or
schema is longer than `DUQ_CONNECTORS_TEXT_LIMIT` bytes, naming what it left out; SHALL cut a call's result, the
whole text the model reads of it, at the last whole character within `DUQ_CONNECTORS_RESULT_LIMIT` bytes and say
so; and SHALL fail a call whose response is longer than `DUQ_CONNECTORS_BODY_LIMIT` bytes.

#### Scenario: Pipeline: Tools past the bounds are left out
- **GIVEN** the limits 2 and 100, and a server that lists `a`, `b` with a description of 200 bytes, `c` and `d`
- **WHEN** it is connected
- **THEN** `a` and `c` are kept, and the text ends with `Left out: b, d`

#### Scenario: Pipeline: A long result is cut
- **GIVEN** the limit 10 and a tool whose result is 25 bytes of ASCII
- **WHEN** it is called
- **THEN** the result is its first 10 bytes and `… (cut: the result was 25 bytes)`

#### Scenario: Pipeline: A long result of structured content is cut
- **GIVEN** the limit 10 and a tool whose result holds no content and the structured content `{"a": "0123456789"}`
- **WHEN** it is called
- **THEN** the result is `{"a":"0123… (cut: the result was 18 bytes)`

#### Scenario: Pipeline: A response past the bound fails the call
- **GIVEN** the limit 1000 and a server whose response is longer
- **WHEN** a tool is called
- **THEN** the result is the error
  `<title> answered with more than 1000 bytes: the answer is longer than Duq reads`
