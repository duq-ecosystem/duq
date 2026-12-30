# owner-identity Specification

## MODIFIED Requirements

### Requirement: A person Duq knows who is not the owner is a stranger
A sender whose account does not resolve to `User.Owner` SHALL never enter `"main"`, run core commands, or decide approval cards. When `Parts.Allowlist` is nil, a text gets the fixed stranger reply; when `Parts.Allowlist` is wired, their first private DM records `pending` and sends one zero-token `Allow / Block` card to the owner, drops `pending`/`blocked` messages and presses unstored, and runs `allowed` DMs in `"dm:<channel>:<sender>"`.

#### Scenario: Pipeline: A person Duq knows who is not the owner is a stranger
- **GIVEN** an agent without `Allowlist` whose identity resolves account `41` to a user who is not the owner, with a command of the core `probe`
- **WHEN** `41` sends `hello`, presses the approval card `1-1`, or presses the choice `probe:one`
- **THEN** the text is answered `This is a private assistant. It does not talk to strangers.` and the presses with nothing, the journal gains no event, and `probe` does not run
