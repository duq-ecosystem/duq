## ADDED Requirements

### Requirement: A sign-in the core's stop ends is told

When the core stops while a sign-in whose link the owner was given is under way, the sign-in SHALL end with the
notice `"<title>" was not signed in to: Duq stopped before the sign-in was finished, and its link is no longer good.`
and the connector SHALL be kept, not connected. A sign-in the core's stop ends before its link, and one ended by the
removal of its connector, SHALL give no notice. A core that is killed tells nothing.

#### Scenario: Duq tells its owner that a restart ended a sign-in
- **GIVEN** the production installation
- **WHEN** the owner asks Duq to connect an MCP server that asks for OAuth, approves the card, does not open the
  link, and `docker compose restart duq` is run
- **THEN** once the core is healthy the owner receives in Telegram one message written by Duq, in the owner's
  language, that says the link is no longer good
- **AND** when the owner then asks Duq for the link again, Duq gives a link whose `state` is not the first one's, and
  signing in through it connects the server

#### Scenario: Pipeline: A sign-in the core's stop ends is given as a notice
- **GIVEN** a sign-in under way at a connection, whose link was given
- **WHEN** the context of the core's run ends
- **THEN** the notice is
  `"<title>" was not signed in to: Duq stopped before the sign-in was finished, and its link is no longer good.`
- **AND** the connector is kept, not connected, and its wait has ended

#### Scenario: Pipeline: A sign-in the core's stop ends before its link gives no notice
- **GIVEN** a server that answers 401 and then nothing
- **WHEN** it is connected, and the context of the core's run ends before `DUQ_CONNECTORS_TIMEOUT` passes
- **THEN** the connection is answered `<title> did not sign in: its sign-in was stopped`, and no notice is given

### Requirement: A sign-in link is asked of Duq, not of the conversation

The description of the tool `connectors_connect` SHALL tell the model that a sign-in link is never repeated from the
conversation, and that connecting the server again gives the link that is good now.

#### Scenario: Duq gives a good link after the core was killed
- **GIVEN** the production installation, and a sign-in whose link Duq gave and the owner did not open
- **WHEN** the core's container is killed (`docker kill`) and started again, and the owner asks Duq for the sign-in
  link again
- **THEN** Duq asks to connect the server again and gives a link whose `state` is not the first one's
