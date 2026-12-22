## MODIFIED Requirements

### Requirement: The port Choices
`internal/channel` SHALL declare the port `Choices`, whose `SendChoices` takes an address, a text and choices, each
an identifier and a label. `SendChoices` delivers `text` as one message, with one button per choice under it; a press
arrives as `Inbound.Press`, a `ChoicePress` with the choice's `ID`.

#### Scenario: Pipeline: A pressed choice arrives with the identifier it was sent with
- **GIVEN** a text sent by `SendChoices` with the choice `engine:native`
- **WHEN** its button is pressed
- **THEN** `Receive` hands over an `Inbound` whose `Press` is the `ChoicePress` `engine:native`
