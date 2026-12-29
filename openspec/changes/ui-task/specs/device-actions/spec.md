## ADDED Requirements

### Requirement: Delegated multi-step desktop screen executor with human-takeover propagation
`ui_task` (`Consequences: false`) SHALL support `domain="screen"` over the existing `ScreenTools` and `CheapEngine`, propagating Duck HUD shared-control interruptions (`interrupted=true` on physical mouse movement or HUD `stop_act`) immediately as `status=interrupted` without executing remaining steps, and halting with `status=needs_owner` when owner credentials or confirmation are required.

#### Scenario: Pipeline: ui_task halts desktop execution immediately on human takeover or owner gate
- **GIVEN** `UITaskTool` wired with an in-memory `nodes.Screen` and a scripted `CheapEngine`
- **WHEN** `screen_act` inside `ui_task(domain="screen")` reports `Interrupted: true` (`"owner moved mouse"`), and when `CheapEngine` encounters a credential/CAPTCHA gate and replies `NEEDS_OWNER: ...`
- **THEN** `ui_task` halts further UI actions immediately and returns `IsError: false` with `status=interrupted` (including the interrupt reason) or `status=needs_owner` respectively
