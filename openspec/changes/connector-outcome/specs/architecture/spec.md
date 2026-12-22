## MODIFIED Requirements

### Requirement: The callback of a sign-in is the HTTP adapter's

The inbound HTTP adapter SHALL read the callback of a sign-in and answer the browser. The sign-ins SHALL hold no
HTTP. The adapter SHALL give the sign-ins the `error` and the `error_description` of the query as they were sent,
and SHALL write neither into its answer.

#### Scenario: Pipeline: The callback answers the browser as before

- **WHEN** the public listener receives a callback with a known state and a code, with a known state and an error,
  and with an unknown state
- **THEN** it answers 200 `Signed in. Return to the chat with Duq.`, 200
  `Not signed in. Return to the chat with Duq.` whatever the error and its description, and 404
  `This sign-in link is no longer good. Ask Duq to connect the server again.`

#### Scenario: Pipeline: The callback gives the sign-ins the error and its description unchanged

- **WHEN** the public listener receives a callback with a known state, `error=invalid_grant` and
  `error_description=Invalid code: this code has already been used`
- **THEN** the sign-ins are refused that state with the code `invalid_grant` and the description
  `Invalid code: this code has already been used`

#### Scenario: The owner manages and uses the connected servers as before

- **WHEN** the owner sends `/connectors`, asks for a tool of a server connected by a sign-in and approves its card,
  asks Duq to search the catalogue for a word, and asks Duq to switch a tool of a connector off and on again
- **THEN** the connectors are listed, the tool's answer follows the approval, servers of the registry are named, and
  the tool's state changes after each approval
