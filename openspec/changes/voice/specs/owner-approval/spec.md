## ADDED Requirements

### Requirement: Fast talker turns do not expire pending approval cards in the default channel

`kind: "talk"` turns committed by `acpserver` SHALL NOT invoke `approvals.closeUnanswered` on pending approvals in `DUQ_DEFAULT_CHANNEL`. When an owner presses `Approve` or `Reject` in `DUQ_DEFAULT_CHANNEL` and the resulting `kindApproval` turn finishes while a live voice session is active, `agent` SHALL notify `acpserver` so `talker` announces the outcome aloud.

#### Scenario: Pipeline: Talker turn preserves pending Telegram approval card
- **GIVEN** an open approval `4-1` shown in `DUQ_DEFAULT_CHANNEL` (`telegram`)
- **WHEN** `acpserver` commits a `kind: "talk"` turn while the user converses on a voice node
- **THEN** approval `4-1` remains open and undecided until the owner presses a button or sends a non-`talk` `kindMessage`
