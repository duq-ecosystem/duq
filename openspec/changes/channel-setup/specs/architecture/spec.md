## REMOVED Requirements

### Requirement: The engine runtime is signed in with one command
**Reason**: `duq login` no longer signs the engine in; the core does it through the default channel.
**Migration**: Requirements `The core signs its engine in through the default channel` and `The terminal sign-in is
gone` of `channel-setup`.
