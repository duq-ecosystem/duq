## ADDED Requirements

### Requirement: The pairing and the closing line are the channel's texts
`duq pair` SHALL show the link with the prompt the default channel's adapter declares and wait with its waiting line;
the installer SHALL close with the adapter's closing line when the run has paired the owner, and without it otherwise.
The pairing of an old configuration SHALL use the variable the adapter declares for its owner.

#### Scenario: Pipeline: The old owner variable is the chosen channel's
- **GIVEN** each offered channel that declares an old owner variable, and an old `.env` that holds `42` in it
- **WHEN** the installer chooses the pairing command
- **THEN** it chooses `duq pair --external-id 42`

#### Scenario: The pairing in Telegram shows Telegram's texts
- **GIVEN** a clean installation where `telegram` was chosen
- **WHEN** the installer pairs the owner and closes
- **THEN** it has shown `Open this link in Telegram`, `Waiting for you in Telegram` and
  `It has written to you in Telegram.`

#### Scenario: Pipeline: A run that pairs no one closes without the channel's line
- **GIVEN** each offered channel in turn as the default channel, and an owner already paired
- **WHEN** the installer closes
- **THEN** nothing follows `Duq is installed.`

#### Scenario: A repeated install command says nothing of Telegram
- **GIVEN** the production installation with an owner
- **WHEN** the install command of `README.md` is run again
- **THEN** it ends with `Duq is installed.` and does not print `It has written to you in Telegram.`

## REMOVED Requirements

### Requirement: The pairing and the closing line speak the channel's texts

**Reason**: its scenario `Pipeline: The closing line is the chosen channel's` demanded a test that compared the
adapter's closing line with itself.

**Migration**: the requirement `The pairing and the closing line are the channel's texts` keeps its text and every
other scenario; the closing line is seen on the production installation by `The pairing in Telegram shows Telegram's
texts`.
