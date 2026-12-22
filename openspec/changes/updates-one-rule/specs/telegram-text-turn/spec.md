## MODIFIED Requirements

### Requirement: Polling continues after a Telegram error
When a `getUpdates` of the receiving or of the pairing fails with a network error or a status other than those of a
rejected token, the adapter SHALL call it again with the same parameters, with a growing pause between attempts made
by the retry library named in the design, in the one function that calls `getUpdates`; the core stays up. A
`getUpdates` whose token Telegram rejects SHALL end either with an error that names the channel's credential.

#### Scenario: Polling continues after a server error
- **GIVEN** a running core whose `getUpdates` call has failed with a network error or a server error of Telegram
- **WHEN** the owner sends `hello`
- **THEN** the owner receives the answer to `hello`

#### Scenario: Pipeline: A failed poll of the receiving is asked again from the same offset
- **GIVEN** a Telegram whose first `getUpdates` fails with a server error and whose second delivers a message
- **WHEN** `Receive` runs
- **THEN** it asks again after a pause with the parameters of the failed call, and hands the message over

#### Scenario: Pipeline: A failed poll of the pairing is asked again
- **GIVEN** a Telegram whose first `getUpdates` fails with a server error and whose second delivers a private
  message with the code
- **WHEN** `Paired` is called with that code
- **THEN** it asks again after a pause with the parameters of the failed call, and returns the sender

#### Scenario: Pipeline: A failed confirmation of the pairing is asked again
- **GIVEN** a Telegram that delivers a private message with the code and fails the next `getUpdates` with a server
  error
- **WHEN** `Paired` is called with that code
- **THEN** it asks for the one update past that message again after a pause, and returns the sender

#### Scenario: Pipeline: A rejected token ends the pairing
- **GIVEN** a Telegram that answers `getUpdates` with the status 401 or 404
- **WHEN** `Paired` is called
- **THEN** it returns an error that names the channel's credential, after one call
