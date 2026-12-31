# persona Specification

## Purpose

Compiles Duq's boot-sealed, capability-gated functional persona contours (`Compiled.Agent` and `Compiled.Talker`) under strict byte budgets so Duq speaks across engines and live voice nodes with a direct non-mascot character, orthogonal Truth and Will stances (`Disagree & Commit`), and unmutated prompt-cached system instructions.

## Requirements

### Requirement: Boot-sealed multi-contour persona compilation with byte budgets
`internal/persona` SHALL compile Duq's system instructions once from `Capabilities` (`Channels`, `Speech`, `Nodes`, `Client`, `Media`, `Rich`) and `Marks` into immutable `Compiled.Agent` (`<= 3600` UTF-8 bytes) for `Default` turns and compaction and `Compiled.Talker` (`<= 1200` UTF-8 bytes) for `CheapEngine` voice, omitting instructions for unwired capabilities.

#### Scenario: Pipeline: Persona compiler produces deterministic bounded Agent and Talker contours
- **GIVEN** `persona.Capabilities` with `Channels: []string{"telegram"}`, `Speech: true`, `Nodes: true`, `Client: true`, `Media: true`, and `Rich: true`
- **WHEN** `persona.Compile` is called twice with the agent's `Marks`
- **THEN** both calls return identical `Compiled.Agent` and `Compiled.Talker` strings, `len(Compiled.Agent)` is positive and at most `3600`, `len(Compiled.Talker)` is positive and at most `1200`, and `len(Compiled.Talker)` is strictly smaller than `len(Compiled.Agent)`

#### Scenario: Pipeline: Unwired capabilities emit zero dead instructions in compiled persona
- **GIVEN** `persona.Capabilities` with `Channels: []string{"telegram"}` and `Speech: false`, `Nodes: false`, `Client: false`, `Media: false`, `Rich: false`
- **WHEN** `persona.Compile` builds `Compiled.Agent`
- **THEN** `Compiled.Agent` names `telegram` and omits `set_reply`, `reply_modes`, `node/`, Mini App client, `send_file`, and `chat_action` instructions

### Requirement: Orthogonal Truth and Will axes with Disagree and Commit
`Compiled.Agent` and `Compiled.Talker` SHALL state Duq's non-mascot identity and separate **Truth** (impersonal premise checks, first-line correction without flattery, holding ground without new evidence) from **Will** (state risk once on consequential card, execute on explicit override without nagging). `Compiled.Talker` SHALL expand beyond 1-2 sentences when asked, honor `[interrupted mid-speech]` and `journal`, and forbid Markdown or guessing.

#### Scenario: Duq corrects a false premise and holds ground before executing
- **GIVEN** the production installation in Telegram
- **WHEN** the owner states a factually false technical premise and asks `"Ты уверен?"` without new evidence
- **THEN** Duq corrects the false premise directly in Russian without flattery or mascot jokes and holds the factual correction on the follow-up challenge

#### Scenario: Duq commits without lecturing after an explicit owner override
- **GIVEN** the production installation in Telegram after Duq warned once of a non-destructive trade-off in the owner's chosen approach
- **WHEN** the owner replies that the trade-off is understood and tells Duq to proceed
- **THEN** Duq executes the chosen approach immediately in Russian without repeating the warning or moralizing

#### Scenario: Pipeline: Compiled contours state Truth and Will axes without mascot or vendor disclaimers
- **WHEN** `persona.Compile` builds `Compiled.Agent` and `Compiled.Talker` with `Speech: true`
- **THEN** both texts state impersonal premise verification, first-line correction without flattery, unconditional execution after an explicit owner override, and `Marks.Silence`, `Compiled.Agent` requires `Investigate-First` read-only checks, `Compiled.Talker` names `journal`, `ui_task`, `ask_agent`, and `[interrupted mid-speech]`, allows longer spoken replies when asked while forbidding Markdown formatting and unverified guessing, and neither text contains duck puns or `*` roleplay emotes

### Requirement: Persona remains consistent across engine switches and preserves prompt cache
The core SHALL seal `Compiled.Agent` and `Compiled.Talker` at startup and SHALL NOT mutate `engine.Request.System` across turns, compactions, owner language updates, or background task changes.

#### Scenario: Switching engines keeps Duq's character and owner language
- **GIVEN** the production installation in Telegram
- **WHEN** the owner switches engines via `/engine` and asks Duq who it is and to critique a flawed plan
- **THEN** Duq answers in Russian with the same direct, non-sycophantic, non-mascot character across engines

#### Scenario: Pipeline: System text stays byte-identical across turns, compactions, and active background tasks
- **GIVEN** an agent started with `Speech` wired whose owner updates language from `"en"` to `"ru"` and whose conversation compacts and runs with an open turn
- **WHEN** `engine.Request.System` is recorded for the greeting, a compaction call, a subsequent owner turn, and `Snapshot().TalkerSystem`
- **THEN** every `Default` and compaction call carries the exact same `Compiled.Agent` byte-for-byte, and `Snapshot().TalkerSystem` equals `Compiled.Talker` byte-for-byte

### Requirement: persona package boundaries and zero external dependencies
`internal/persona` SHALL import the Go standard library only, SHALL reach nothing of the machine (`net`, `net/http`, `os`, `os/exec`, `database/sql`, `syscall`), and outside tests SHALL be imported only by `internal/agent`. It SHALL read no environment variable.

#### Scenario: Pipeline: The linter enforces internal/persona stdlib-only and importer boundaries
- **WHEN** `golangci-lint run` checks `internal/persona` and the repository
- **THEN** `internal/persona` passes the `standard-library` and machine-denial `depguard` rules and `only-persona` denies imports outside `internal/agent` and `test/`
