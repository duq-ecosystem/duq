# Capability map

Status: DRAFT. This file lists what Duq is meant to do, stated as what the user observes. It is not a specification.

How to use this file:

- A capability enters the code only through its own OpenSpec change. The change name is the capability ID.
- The spec of a capability, once archived, is `openspec/specs/<ID>/spec.md`.
- `Order` is set by the project owner. A capability without an order number must not be started.
- Do not infer mechanisms from a row. A row names a result, not a design.
- Status values: `planned`, `in-progress`, `done`.

## Ordered

| Order | ID | The user observes | Status |
|---|---|---|---|
| 0 | `foundation` | Nothing yet: repository, core, Postgres, bus, node, compose, checks, and CI exist and start | done |
| 1 | `telegram-text-turn` | Sends text to Duq in a private Telegram chat and gets a text answer | done |
| 2 | `specialists` | Work of one area is done by a specialist in its own context; the conversation with Duq stays small | planned |
| 3 | `task-board` | Tasks and project documents are kept by Duq, private to the user | planned |

## Unordered

### Conversation

| ID | The user observes | Status |
|---|---|---|
| `live-answer` | The answer appears as it is written; a "typing" status while Duq works | planned |
| `message-queue` | Messages sent while Duq is busy are handled in order; none is lost | planned |
| `stop-and-steer` | Can stop the current turn or add to it with a new message | planned |
| `voice-messages` | Sends a voice message and is understood; can get a voice answer | planned |
| `images-and-files` | Sends a photo or a file and asks about it; receives files and images | planned |
| `group-chats` | Duq takes part in a group chat when addressed | planned |
| `rich-replies` | Buttons, polls, reactions, edits, pinned messages | planned |
| `proactive-messages` | Duq writes first: reminders, a morning summary, things that need attention | planned |

### Memory and people

| ID | The user observes | Status |
|---|---|---|
| `long-term-memory` | A fact from one conversation is available in another | planned |
| `forgetting` | A fact, or everything about a person, is removed on request | planned |
| `people` | Duq knows who is who; each person has their own rights and their own memory | planned |
| `family-and-friends` | Other people talk to the same Duq within limits the owner sets | planned |

### Approvals

| ID | The user observes | Status |
|---|---|---|
| `owner-approval` | An action with consequences waits for the owner's explicit confirmation in the chat | planned |

### Tools

| ID | The user observes | Status |
|---|---|---|
| `notes` | Duq reads, searches, and writes the owner's Obsidian vault | planned |
| `google-workspace` | Gmail, Google Calendar, Google Drive | planned |
| `documents` | Duq produces documents, spreadsheets, and slides | planned |
| `information` | Weather, news, places, and location | planned |
| `music` | Spotify playback and library | planned |
| `smart-home` | State and control of home devices | planned |
| `shopping` | Search, orders, tracking, after-sale questions; a purchase only after approval | planned |
| `external-connectors` | The owner connects third-party MCP servers | planned |
| `triggers` | "Do this at a time" and "do this when that happens" | planned |

### Devices

| ID | The user observes | Status |
|---|---|---|
| `nodes` | Duq acts on machines where a node is installed: server, PC, phone | planned |
| `device-actions` | Duq runs commands, reads the screen, sends and reads messages on a device | planned |
| `browser` | Duq operates a browser: opens sites, reads and fills pages | planned |
| `clients` | Android app, web chat, iOS app | planned |

### Self-development

| ID | The user observes | Status |
|---|---|---|
| `self-change` | A task on the board goes through spec, code, review, and release with the owner's approval | planned |
| `observation` | Duq notices its own failures and reports them to the owner | planned |
| `releases` | A new version reaches the server only after the owner's confirmation | planned |
