## REMOVED Requirements

### Requirement: The installer finds the bot and its owner
**Reason**: The installer asked the person who had just written to the bot whether that sender was them; the answer is
known, so the question and its scenario `Declined owner waits for the next sender` go.
**Migration**: Replaced by `The installer finds the bot and takes its first sender as the owner`, which keeps the token
question and its scenario `Invalid bot token is asked again` unchanged.

## ADDED Requirements

### Requirement: The installer finds the bot and takes its first sender as the owner
Without a bot token the installer SHALL ask for one and check it with Telegram. Without an owner identifier it SHALL
print the link of the bot, wait for the first private message to the bot, print `Owner: <name> (<id>)` of its sender
and take that sender as the owner without a question. The message that named the owner SHALL NOT start a turn.

#### Scenario: Install takes the first sender as the owner
- **GIVEN** an empty install directory, and a bot `duq_bot`
- **WHEN** the token is entered and the user `Ann` with the identifier 42 presses Start
- **THEN** the installer has printed `https://t.me/duq_bot` and `Owner: Ann (42)`, and goes on without a question about
  the owner
- **AND** `.env` holds the token and `DUQ_TELEGRAM_OWNER_ID=42`
- **AND** the core, once started, answers nothing to that Start

#### Scenario: Invalid bot token is asked again
- **WHEN** a token that Telegram refuses is entered, and then a valid one
- **THEN** the installer prints `Telegram refused this token.` and asks again, and `.env` holds the valid token
