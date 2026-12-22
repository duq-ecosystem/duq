## MODIFIED Requirements

### Requirement: The port Approvals
`internal/channel` SHALL declare the port `Approvals`. `SendApproval` sends an `ApprovalCard` (the approval's
identifier, tool, description and arguments) as one message and returns its identifier; `ResolveApproval` removes
its buttons, and returns nil if already removed. A press arrives as an `ApprovalPress`: the identifier, and whether
approved. An approval's identifier holds no `:`; an adapter may rely on it. Both buttons' words are the adapter's;
the port names no decision's outcome.

#### Scenario: Pipeline: A card resolved twice is resolved
- **GIVEN** a card whose buttons the platform has already removed
- **WHEN** `ResolveApproval` is called for it
- **THEN** it returns nil
