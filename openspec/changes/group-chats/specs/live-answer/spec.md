# live-answer Specification

## MODIFIED Requirements

### Requirement: The answer appears as it is written
In a private chat (`"main"` or `"dm:*"`), from the start of a turn until its outcome is sent, the core SHALL show a Telegram draft with one non-zero draft identifier via `sendMessageDraft` / `sendRichMessageDraft`, leaving no draft after the final message. In group sessions (`"group:*"`), the core SHALL NOT send streaming drafts, sending a typing chat action instead.

#### Scenario: Owner sees the answer grow
- **GIVEN** a running core
- **WHEN** the owner sends `Write a story of about 300 words about a duck.` in private chat
- **THEN** before the final message arrives, the chat shows a draft whose text grows at least twice while the model writes, and no draft remains after the final message

#### Scenario: Every engine streams
- **GIVEN** a running core with the engine `claude`, then `antigravity`, then `native`
- **WHEN** the owner sends `Write a story of about 300 words about a duck.` on each in private chat
- **THEN** each time the chat shows a draft whose text grows before the final message arrives

#### Scenario: The greeting of a version streams
- **GIVEN** a core on a version the owner has not been greeted on
- **WHEN** the core starts
- **THEN** the greeting appears in the owner's chat as a growing draft before its final message

#### Scenario: Pipeline: Group turns suppress streaming drafts
- **GIVEN** an allowlisted group turn in `"group:telegram:-1001"` on a channel implementing `Drafts`
- **WHEN** the engine streams reasoning and partial text and returns the final answer
- **THEN** zero `Draft` calls are made for the group turn and only the final reply is sent
