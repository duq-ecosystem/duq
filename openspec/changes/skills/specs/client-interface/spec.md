## ADDED Requirements

### Requirement: ClientService manages skills through the shared skill actions
`ClientService` SHALL expose `ListSkills`, `GetSkill`, `SaveSkill`, and `DeleteSkill` authenticated by the launch/node auth interceptor, delegating to `client.SkillActions` (`List`, `Get`, `Save`, `Delete`), mapping `ErrInvalidSkill` to `invalid_argument` and `ErrSkillNotFound` to `not_found`, and returning `unimplemented` when unconfigured (`A-26`).

#### Scenario: Pipeline: ClientService skill RPCs delegate to SkillActions and map validation and not-found errors
- **GIVEN** `client.Handler` wired with `WithSkills`
- **WHEN** `SaveSkill`, `ListSkills`, `GetSkill`, and `DeleteSkill` are called with valid skills, an invalid skill, and an unknown skill name
- **THEN** valid calls delegate 1-to-1 to `SkillActions`, invalid inputs return `invalid_argument`, and missing skills return `not_found`
