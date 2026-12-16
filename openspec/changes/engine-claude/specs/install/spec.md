## MODIFIED Requirements

### Requirement: The installer offers the engines

Without an engine name the installer SHALL list every engine adapter by number and name and ask for a number. The
model and the provider's address SHALL be the ones the chosen adapter names.

#### Scenario: Install offers the engine adapters
- **WHEN** the installer needs the engine and `1` is entered
- **THEN** it has printed `1) antigravity`, `2) claude` and `3) native`
- **AND** `.env` holds `DUQ_ENGINE=antigravity` and the model of that adapter

#### Scenario: Unknown engine choice is asked again
- **WHEN** `7` is entered where three engines are offered, and then `1`
- **THEN** the installer asks again, and `.env` holds the first engine

#### Scenario: Install writes the address of the chosen engine
- **WHEN** the installer needs the engine and `3` is entered
- **THEN** `.env` holds `DUQ_ENGINE=native`, `DUQ_ENGINE_MODEL=deepseek-flash` and
  `DUQ_ENGINE_URL=https://api.deepseek.com`

#### Scenario: Install sets the Claude engine up
- **GIVEN** an empty install directory and no runtime on the machine
- **WHEN** the installer needs the engine and `2` is entered
- **THEN** the installer of the Claude CLI has run once
- **AND** `.env` holds `DUQ_ENGINE=claude`, `DUQ_ENGINE_MODEL=default`, an empty `DUQ_ENGINE_URL`, and a
  `DUQ_ENGINE_RUNTIME` that names the installed executable
