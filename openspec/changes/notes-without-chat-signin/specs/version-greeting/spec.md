## ADDED Requirements

### Requirement: The notes of 0.0.0.0 do not promise a sign-in in the chat
`internal/version/notes/0.0.0.0.md` SHALL hold no line that says the engine is signed in in the chat, since the engine
is signed in on the installer's terminal. Its lines SHALL be:

```
- I talk with you in Telegram: write to me there in plain text and I answer.
- I keep our whole conversation and remember it after a restart.
- A long conversation goes on: I summarise its old parts myself.
- Only you, my owner, can talk to me; anyone else is told that I am private.
- When I come up on a new version, I tell you what it brought.
```

#### Scenario: Pipeline: No line of the notes signs the engine in in the chat
- **GIVEN** the notes of the version of `internal/version/VERSION`
- **WHEN** the tests of `internal/version` run
- **THEN** no line of the notes names both a sign-in and the chat

#### Scenario: The greeting of 0.0.0.0 does not ask for a sign-in in the chat
- **GIVEN** the production installation, whose journal holds no input with the origin `version:0.0.0.0`
- **WHEN** the pipeline deploys the commit whose `internal/version/VERSION` holds `0.0.0.0`
- **THEN** the greeting the owner receives in Telegram does not say that the engine is signed in in the chat
