## MODIFIED Requirements

### Requirement: Everything that starts a turn enters through the inbox
An input SHALL become a turn only by being appended to the journal as one `input.received`, which names the origin,
the kind, the channel, the address and the text. The journal is the queue of inputs: no broker and no second store
holds one. The core SHALL append one `input.received` per origin: an input whose origin the journal already holds
SHALL be confirmed and change nothing.

#### Scenario: Input published twice is recorded once
- **GIVEN** a running core
- **WHEN** the channel hands the core twice the same message of the owner, with an origin O that the journal does not
  hold and the text `hello`
- **THEN** the owner receives exactly one answer
- **AND** the table `events` holds exactly one row with the origin O

## REMOVED Requirements

### Requirement: An invalid input is dropped
**Reason**: An input no longer arrives as a message of a bus: the core appends it itself, from a channel it runs.
**Migration**: None; nothing outside the core can hand it an input.
