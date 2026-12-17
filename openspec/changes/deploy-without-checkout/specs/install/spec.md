## MODIFIED Requirements

### Requirement: The installer pairs the owner
After it has written `.env` and before the engine's sign-in, the installer SHALL run `duq pair --status` in the core's
container as it runs `duq login --status`, and nothing more when an owner exists. Otherwise it SHALL run `duq pair`
there on its terminal, or, when the previous `.env` holds `DUQ_TELEGRAM_OWNER_ID` other than empty and `0`,
`duq pair --external-id <that value>`. Any other status, or a failed pairing, SHALL fail the installer. `.env` SHALL
NOT hold `DUQ_TELEGRAM_OWNER_ID`.

#### Scenario: Install pairs the owner by the link
- **GIVEN** an empty install directory, and a bot `duq_bot`
- **WHEN** the token and the engine are entered, and the user `Ann` opens the printed link in Telegram
- **THEN** the installer has printed `Open this link in Telegram: https://t.me/duq_bot?start=<code>` and `Owner: Ann`,
  and goes on to the engine's sign-in
- **AND** `.env` holds the token and no `DUQ_TELEGRAM_OWNER_ID`
- **AND** the core, once started, greets Ann and answers nothing to that Start

#### Scenario: Paired owner is not paired again
- **GIVEN** an installation with an owner
- **WHEN** the install command runs
- **THEN** it prints nothing about the owner and has not run `duq pair` without `--status`

#### Scenario: Install upgrades an owner identifier to the paired owner
- **GIVEN** the production installation whose `.env` holds `DUQ_TELEGRAM_OWNER_ID` of the owner, and a database without
  an owner
- **WHEN** the pipeline deploys this change, without a terminal
- **THEN** the deployment succeeds, the installer has printed `Owner: <that identifier>`, and `.env` no longer holds
  `DUQ_TELEGRAM_OWNER_ID`
- **AND** the owner receives no second greeting, and the owner's next message `hello` is answered

#### Scenario: Pipeline: An owner identifier of the old configuration chooses the pairing without a dialogue
- **WHEN** the installer chooses the pairing command for an old `.env` with `DUQ_TELEGRAM_OWNER_ID=42`, with
  `DUQ_TELEGRAM_OWNER_ID=0`, and without the variable
- **THEN** it chooses `duq pair --external-id 42`, `duq pair`, and `duq pair`
