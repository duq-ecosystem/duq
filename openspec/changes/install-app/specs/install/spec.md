## REMOVED Requirements

### Requirement: The installer pairs the owner
**Reason**: The pairing by the owner identifier of an older configuration (`DUQ_TELEGRAM_OWNER_ID`) is gone with
`channel.Install.OldOwner`: every installation keeps its owner in the database.
**Migration**: None; the pairing is the requirement `The installer pairs the owner in the database`.

## ADDED Requirements

### Requirement: The installer pairs the owner in the database
After it has written `.env`, the installer SHALL run `duq pair --status` in the core's container, and nothing more when
an owner exists. Otherwise it SHALL run `duq pair` there on its terminal. Any other status, or a failed pairing, SHALL
fail the installer. Every installation keeps its owner in the database: the installer reads no owner identifier of
an older configuration.

#### Scenario: Install pairs the owner by the link
- **GIVEN** an empty install directory, and a bot `duq_bot`
- **WHEN** the token and the engine are entered, and the user `Ann` opens the printed link in Telegram
- **THEN** the installer has printed `Open this link in Telegram: https://t.me/duq_bot?start=<code>` and `Owner: Ann`,
  and goes on to the engine's sign-in
- **AND** `.env` holds no token
- **AND** the core, once started, greets Ann and answers nothing to that Start

#### Scenario: Paired owner is not paired again
- **GIVEN** an installation with an owner
- **WHEN** the install command runs
- **THEN** it prints nothing about the owner and has not run `duq pair` without `--status`
