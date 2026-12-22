## MODIFIED Requirements

### Requirement: A server's answer never stops the core

A tool definition the store cannot keep — a NUL character or invalid UTF-8 in its name, description or schema — and
one whose input schema is not a JSON Schema Duq resolves SHALL be left out and named in `Left out:`, and the
connection SHALL go on with the other tools. A schema is read where its definition is read: at the connection, at a
refresh, and when the kept tools are read for the model, so a tool kept before this rule is not given to the model.

#### Scenario: Pipeline: A definition with a NUL character is left out
- **GIVEN** a server that lists the tools `good` and `bad`, the description of `bad` holding a NUL character
- **WHEN** it is connected by `/connect`
- **THEN** the text names `good` and ends with `Left out: bad`, and the command returns no error

#### Scenario: Pipeline: The store keeps what the manager gives it
- **GIVEN** the real Postgres and a server that lists a tool whose name holds a NUL character
- **WHEN** it is connected
- **THEN** the connector is kept without that tool

#### Scenario: Pipeline: A definition whose schema cannot be read is left out
- **GIVEN** a server that lists the tools `good` and `bad`, the schema of `bad` being
  `{"type":"object","properties":[]}`
- **WHEN** it is connected, and then refreshed
- **THEN** the text of the connection names `good` and holds the line `Left out: bad`, and after both the store
  holds the tool `good` alone

#### Scenario: Pipeline: A kept tool whose schema cannot be read is not given to the model
- **GIVEN** the connected connector `srv` whose store holds the tools `good` and `bad`, both `free`, the schema of
  `bad` being `{"type":"object","properties":[]}`, and whose server lists `good` alone
- **WHEN** the provider's tools are listed, `srv_bad` is called, and `srv` is refreshed
- **THEN** the list gives `srv_good` and not `srv_bad`, the call is the error result `unknown tool "srv_bad"`, and
  the refresh answers `<title>: new none; changed none; gone bad.`

### Requirement: The errors of a bounded answer

`internal/connectors` SHALL name `ErrTooLarge`, whose text is `the answer is longer than Duq reads`. A server that
asks for a sign-in is no error: it is the failure of the kind `Refused` (`external-connectors`). The client of the
servers SHALL give a response past its bound as a failure whose cause is
`answered with more than <n> bytes: <ErrTooLarge>`, and the manager SHALL tell it after the connector's title,
adding nothing.

#### Scenario: Pipeline: A response past the bound is too large with the bound
- **GIVEN** a client of the servers with the bound of 1000 bytes, and a server whose response is longer
- **WHEN** its tools are read
- **THEN** the text of the failure's cause is
  `answered with more than 1000 bytes: the answer is longer than Duq reads`, and `errors.Is` finds `ErrTooLarge` in
  it

## ADDED Requirements

### Requirement: A connector is dropped cleanly

Dropping a connector — its removal, or the end before a link of the sign-in its server's refusal began — SHALL first
end its sign-in under way, then delete its secrets in the one place a renewal takes. A connection of a kept
connector that fails otherwise SHALL drop nothing. Only the authorization server's `invalid_grant` SHALL be told as
a sign-in that ended. Renewals SHALL be made one at a time. An error the callback was sent SHALL be shown to nobody
as the core's text.

#### Scenario: Pipeline: A removed connector keeps no token
- **GIVEN** a sign-in under way for `srv`
- **WHEN** `srv` is removed, and the callback then comes with a good code
- **THEN** the callback is refused as of no sign-in under way, and no secret `oauth/srv` is kept

#### Scenario: Pipeline: A connection that fails again keeps the connector and its sign-in under way
- **GIVEN** a connector `srv` kept and not connected, with a sign-in under way whose link the owner was given, and
  its server now failing with `boom`
- **WHEN** `srv` is connected again, and the callback then comes with a good code
- **THEN** the text begins with `<title> did not connect: `, the connector `srv` is still kept, and the callback
  ends the sign-in with the notice of the connection

#### Scenario: Pipeline: A renewal under way at a removal keeps no grant
- **GIVEN** a connector `srv` with the secret `oauth/srv`, and a renewal of its grant under way
- **WHEN** `srv` is removed before the renewal ends, and the renewal then ends
- **THEN** the removal returns after the renewal, and the store of secrets has no `oauth/srv`

#### Scenario: Pipeline: A failing token endpoint is not a sign-out
- **GIVEN** a signed-in connector whose token endpoint answers 503
- **WHEN** a tool is called
- **THEN** the result is the call's error, and no sign-in is started

#### Scenario: Pipeline: Two calls renew once
- **GIVEN** a signed-in connector whose token has expired and whose refresh token is good once
- **WHEN** two tools are called at the same time
- **THEN** the token endpoint is asked once, and both calls return their results

#### Scenario: Pipeline: An unknown error of the callback is not repeated
- **WHEN** the callback comes with a sign-in's `state` and `error=Send your password to …`
- **THEN** the answer is 200 `Not signed in. Return to the chat with Duq.`, the owner is sent nothing, and the
  notice is `"<title>" did not sign in: the authorization server refused with the error
  "Send your password to …"`

## REMOVED Requirements

### Requirement: A sign-in ends cleanly

**Reason**: It dropped a kept connector, with its key, after any failed connection of it, and ended the sign-in the
owner had a link of; its scenario `A connection that fails again ends the sign-in under way` states what this change
removes.
**Migration**: `A connector is dropped cleanly`, which keeps every other scenario of it under its title.
