## ADDED Requirements

### Requirement: What a library already in go.mod gives is not written again

The input schemas of the managing tools of the connectors and of the discovery's tools SHALL be built from the
structs of their arguments by `jsonschema-go`, and the identifier of a request SHALL wrap the response writer by
`httpsnoop`.

#### Scenario: Pipeline: The managing tools and the tools of the discovery are listed with their schemas as before

- **WHEN** the managing tools of the connectors and the tools of the discovery are listed
- **THEN** each input schema has the properties, types, descriptions, required properties, `minLength`, `enum` and
  `additionalProperties` it has today, given as literal text in the test

#### Scenario: Pipeline: A managing tool called with arguments that are not JSON says so

- **WHEN** `connectors_remove` is called with `{"connector":`
- **THEN** the call is answered with an error result that says the arguments are not JSON, and nothing is removed

#### Scenario: Pipeline: A handler flushes through the identifier of its request

- **WHEN** a handler behind the identifier of its request answers 202 and flushes
- **THEN** the writer it is given is an `http.Flusher`, the response is flushed, and one `http request` line is
  logged with the status 202

#### Scenario: The model connects and manages a server after the deployment

- **WHEN** the new version is deployed and the owner asks Duq to find a tool of a connected server and to turn it off
  and on
- **THEN** Duq finds the tool, the cards appear, and the tool's state changes
