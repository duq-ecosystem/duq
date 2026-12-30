# telegram-text-turn Specification

## MODIFIED Requirements

### Requirement: The application is made of parts with one duty each
`internal/agent` SHALL hold one part per duty: `ledger.go` (journal appender and fold), `intake.go` (identity and allowlist routing), `turns.go` (turn loop, quarantine, and delivery), `events.go` (stored forms and multi-session `threads` fold), `context.go` (model framing), `chats.go` (`manage_chats` tool and passive room buffers), `notice.go`, `agent.go`, and the files declared by companion capabilities.

#### Scenario: Pipeline: A repeated origin is kept once by the ledger
- **GIVEN** an agent whose journal holds the `input.received` with the origin `telegram:7`
- **WHEN** the channel hands over the owner's message `7` again
- **THEN** handing it over succeeds, the journal holds one `input.received` of that origin, and no turn starts

## REMOVED Requirements

### Requirement: Only the owner's private messages are served
**Reason**: Superseded by allowlisted group/supergroup participation and quarantined non-owner DM allowlisting in `group-chats`.
**Migration**: Owner private messages continue in `"main"` unchanged; group updates and non-owner DMs are governed by `identity.Allowlist` (`group-chats` specification).

## ADDED Requirements

### Requirement: Inbound routing preserves owner main chat and gates groups and stranger DMs
The core SHALL route the owner's private messages and approval presses to `"main"`, and SHALL admit group messages and non-owner DMs only through `identity.Allowlist` (falling back to the fixed stranger reply when `Allowlist` is nil). Non-owner approval card presses SHALL always be ignored unstored.

#### Scenario: Pipeline: Unallowlisted group message from stranger leaves chat and stores nothing
- **GIVEN** a core with `Allowlist` whose owner is `4242` and an unallowlisted group `-1009`
- **WHEN** stranger `41` sends `hello` in `-1009`, and the owner then sends `second` in private DM
- **THEN** `LeaveChat` is called for `-1009`, zero turns run for `-1009`, and the owner receives one answer to `second` in `"main"`

#### Scenario: Pipeline: Approval card callbacks remain owner-only when Allowlist is enabled
- **GIVEN** a core with `Allowlist` enabled and a pending approval `7-1` posted to the owner's private chat
- **WHEN** non-owner `41` sends an `ApprovalPress` on `7-1`, and the owner then approves `7-1`
- **THEN** the non-owner press is ignored unstored and the owner's press resolves `7-1` in `"main"`
