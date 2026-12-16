## ADDED Requirements

### Requirement: The key question shows its input and asks again after an empty answer
The question `API key of the model provider:` SHALL show what is typed or pasted. On a terminal a bracketed paste
SHALL yield the pasted text without its markers, and a control key that does not edit the line SHALL add nothing. An
empty answer SHALL be asked again without asking the provider.

#### Scenario: Pasted key is shown and accepted
- **GIVEN** the install command with the engine `native` at `API key of the model provider:` on a terminal in
  bracketed paste mode, and a key K the provider accepts
- **WHEN** the owner pastes K and presses Enter
- **THEN** the terminal shows K after the question, and the command goes on without `The provider refused this key.`

#### Scenario: Empty key is asked again
- **GIVEN** the install command with the engine `native` at `API key of the model provider:`
- **WHEN** the owner presses Enter with nothing typed, or after a control key such as Ctrl+V that the terminal does
  not paste on
- **THEN** the question is shown again, without `The provider refused this key.`
