## MODIFIED Requirements

### Requirement: A connector is dropped cleanly

Dropping a connector — its removal, or the end before a link of the sign-in its server's refusal began — SHALL first
end its sign-in under way, then delete its row, which holds its keys and its grant. It SHALL wait for no renewal:
a renewal that ends after the connector was dropped SHALL keep nothing. A connection of a kept connector that
fails otherwise SHALL drop nothing. Only the authorization server's `invalid_grant` SHALL be told as a sign-in that
ended. Renewals SHALL be made one at a time. An error the callback was sent SHALL be shown to nobody as the core's
text.

#### Scenario: Pipeline: A removed connector keeps no token
- **GIVEN** a sign-in under way for `srv`
- **WHEN** `srv` is removed, and the callback then comes with a good code
- **THEN** the callback is refused as of no sign-in under way, and no grant is kept: a server then connected as
  `srv` holds none

#### Scenario: Pipeline: A connection that fails again keeps the connector and its sign-in under way
- **GIVEN** a connector `srv` kept and not connected, with a sign-in under way whose link the owner was given, and
  its server now failing with `boom`
- **WHEN** `srv` is connected again, and the callback then comes with a good code
- **THEN** the text begins with `<title> did not connect: `, the connector `srv` is still kept, and the callback
  ends the sign-in with the notice of the connection

#### Scenario: Pipeline: A renewal under way at a removal keeps no grant
- **GIVEN** a connector `srv` with a kept grant, and a renewal of its grant under way
- **WHEN** `srv` is removed before the renewal ends, a server is connected as `srv`, and the renewal then ends
- **THEN** the removal returned while the renewal was under way, and the kept `srv` holds no grant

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
