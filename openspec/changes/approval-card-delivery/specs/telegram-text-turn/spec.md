# Spec Delta

## ADDED Requirements

### Requirement: A press acknowledged too late is still taken
A press on an approval button that Telegram no longer lets the bot acknowledge SHALL be handed to the core and its
update SHALL be confirmed, as for any other press. Any other failure of the acknowledgement SHALL fail taking the
update.

#### Scenario: Pipeline: A press acknowledged too late is still taken
- **GIVEN** a Telegram channel whose `answerCallbackQuery` is refused with `400` and the description
  `Bad Request: query is too old and response timeout expired or query ID is invalid`
- **WHEN** `Receive` takes update `55`, a private `callback_query` pressing `Approve` on `7-1`
- **THEN** the press is handed to `accept` once, `Receive` does not fail, and the next poll asks from offset `56`

#### Scenario: Pipeline: Another failure of the acknowledgement leaves the update unconfirmed
- **GIVEN** a Telegram channel whose `answerCallbackQuery` is refused with `500`
- **WHEN** it takes a private `callback_query` pressing `Approve` on `7-1`
- **THEN** taking the update fails with the error of the acknowledgement, so that its offset is not confirmed

### Requirement: A long approval card is sent in parts
An approval card whose text is longer than one Telegram message SHALL be sent whole as several messages, cut by the
rule a long answer is cut by, with the `Approve` and `Reject` buttons under the last message only. The channel SHALL
return the identifier of that last message.

#### Scenario: Pipeline: A card longer than one message is sent in parts with the buttons under the last
- **GIVEN** a Telegram channel talking to a round-tripper transport, and a card for approval `7-1` whose arguments are
  50 lines of 100 characters, 5000 in all
- **WHEN** `SendApproval` is called with that card
- **THEN** it posts two messages, each of at most 4096 UTF-16 code units, whose texts joined are the whole card; the
  first has no buttons, the second has `Approve` (`ap:7-1:1`) and `Reject` (`ap:7-1:0`); and it returns the identifier
  of the second message
