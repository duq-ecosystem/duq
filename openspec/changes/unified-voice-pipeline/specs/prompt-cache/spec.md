## MODIFIED Requirements

### Requirement: A call begins with the whole request of the call before it
Between compactions without concurrent `kind="talk"` interleaving, every model call SHALL begin with the same system text, summary, and prior messages in order, adding only new outcomes and inputs. Whenever a `Cheap` or `kind="talk"` turn commits, `s.talkGen` SHALL increment and `s.session` SHALL clear; a `Default` reply updates `s.session` only when `t.talkGenAtStart == s.talkGen`.

#### Scenario: Pipeline: the next turn's context continues the previous one
- **GIVEN** a journal with two answered turns and the input of a third
- **WHEN** the context of the third turn's call is assembled
- **THEN** it begins with every message of the context of the second turn's call, in the same order and with the same
  text, followed by the answer of the second turn and the input of the third

#### Scenario: Pipeline: a failed turn keeps the beginning of the context
- **GIVEN** a journal with an answered turn, a failed turn and the input of a third
- **WHEN** the context of the third turn's call is assembled
- **THEN** it begins with every message of the context of the failed turn's call, followed by the failure of that turn
  and the input of the third

#### Scenario: Pipeline: the native request of a turn begins with the request of the turn before
- **GIVEN** the contexts of two successive calls of a conversation with a summary
- **WHEN** the adapter `native` builds the messages of the provider's request for each
- **THEN** every message of the first request but its last is the same, by role and by content, as the message at the
  same place of the second, and the last message of the first is the beginning of the message at its place of the
  second

#### Scenario: Pipeline: Talk turn invalidates stale Default engine session
- **GIVEN** a `Default` turn started at `talkGen == 0` while a `kind="talk"` turn commits (`talkGen == 1`)
- **WHEN** the `Default` turn finishes with session `s-stale`
- **THEN** `s.session` remains empty so the next `Default` call rebuilds from the updated chronological context
