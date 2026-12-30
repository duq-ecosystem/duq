# Capability map

This file lists what Duq is meant to do, stated as what the user observes. It is not a specification.

How to use this file:

- A capability enters the code only through its own OpenSpec change. The change name is the capability ID.
- The spec of a capability, once archived, is `openspec/specs/<ID>/spec.md`.
- Readiness, priority, and dependencies (`depends_on`) between capabilities are tracked on the project task board
  (`A-21`); unblocked capabilities may be developed in parallel in isolated worktrees.
- Do not infer mechanisms from a row. A row names a result, not a design.
- Status values: `planned`, `in-progress`, `done`.
- A tool capability is delivered by connecting an MCP server, not by code in this repository, unless its change says
  otherwise.

## Core

The rows `external-connectors`, `connector-sign-in`, `tool-discovery` and `local-connectors` are the four parts of one
feature, the connectors, and connect MCP servers; each part is a change of its own.

| ID | The user observes | Status |
|---|---|---|
| `foundation` | Nothing yet: repository, core, Postgres, node, compose, checks, and CI exist and start | done |
| `telegram-text-turn` | Sends text to Duq in a private Telegram chat and gets a text answer | done |
| `architecture` | Nothing new: the text turn runs through the target architecture; the conversation survives a lost runtime session | done |
| `install` | Installs and upgrades Duq by one command; Duq writes to its owner first; a signed-out engine says how to fix it | done |
| `context-compaction` | A conversation of any length continues; old parts are summarised by Duq itself | done |
| `engine-native` | Duq runs on its own engine with a model called by API | done |
| `engine-claude` | Duq runs on Claude by the owner's subscription | done |
| `owner-identity` | Becomes Duq's owner by a link with a one-time code; anybody else is told that Duq is private | done |
| `installer-ui` | Installs Duq through a styled dialogue on a terminal: a menu of engines, animated steps, a step's output only when it fails | done |
| `signin-terminal` | The installer signs the engine in on its terminal: every engine's link and question through one screen of Duq's | done |
| `version-greeting` | When Duq comes up on a new version, it greets its owner in the default channel with a message it writes itself, naming the version and telling what the owner can do now that came with it | done |
| `channel-choice` | The installer asks which channel Duq talks in, from the channel adapters that implement the pairing; every question and text of a channel comes from its adapter | done |
| `signin-retry` | A refused key or code of the sign-in is shown and asked again on the spot, with a new link where the engine has one | done |
| `signin-outcome` | After the code or key of the sign-in is submitted, the terminal shows it is being checked until the outcome; the pasted Claude code is submitted; a Claude CLI that shows no outcome is named with what its screen showed | done |
| `link-buttons` | Every link the installer shows has an Open and a Copy link button and opens by a Ctrl+click, never by itself | done |
| `signin-native-screens` | The engines `claude` and `antigravity` sign in on their CLIs' own screens on the owner's terminal: the owner opens the CLI's link and types the code into the CLI; Duq draws and types nothing of it | done |
| `link-without-buttons` | The pairing link has no buttons: the link itself opens by a Ctrl+click and is copied from its right-click menu, as the hint under it says | done |
| `notes-without-chat-signin` | The notes of `0.0.0.0`, which the greeting retells and the release shows, do not say the engine is signed in in the chat | done |
| `signin-terminal-handback` | After the Claude sign-in the owner's terminal is handed back whole: nothing of Duq's reads it after the CLI has exited, so a terminal's late reply reaches its next reader | done |
| `claude-default-opus` | Duq on the engine `claude` answers on Claude Opus by default | done |
| `stray-terminal-reply` | A second install over a slow link shows the engine CLI's sign-in screen without a terminal's reply in front of it; Ctrl-C at a step of the installer still ends it | done |
| `formatted-answers` | Formatting in Duq's answer is shown in Telegram as formatting (bold, italic, code, links, lists, headings, quotations, tables), never as raw markup characters, in a long answer's every part | done |
| `chosen-silence` | Duq answers what needs an answer and may stay silent on what does not, such as a bare `/start`; a normal message gets a normal answer and a failure is still reported | done |
| `live-answer` | The answer appears in Telegram as it is written, the model's latest thought in Telegram's thinking block above it | done |
| `prompt-cache` | Nothing new in the chat: the calls of a conversation begin the same way, so a provider's prompt cache serves them, and the journal records how many input tokens each call read from the cache | done |
| `start-signal` | Pressing Start in the bot's chat, or sending a bare `/start`, gets no answer and starts no turn; a stranger's `/start` still gets the stranger's reply, and any other command reaches the model as before | done |
| `test-pyramid` | Nothing changes in the chat; the logic is covered by unit tests that need only the Go toolchain and take seconds, and the real Postgres and Compose are started once, only for the tests of the adapters, the migrations and the stack | done |
| `secrets` | Nothing changes in the chat; Duq keeps its own keys sealed in its database: the bot token and the provider's key leave `.env` and the plain table | done |
| `engine-isolation` | Nothing changes in the chat; a subscription runtime runs in a container of its own, apart from Duq's database and keys, with its own sign-in | done |
| `node-link` | Nothing changes in the chat; the node connects to the core with its own key over the stream it opens to the core | done |
| `input-types` | Nothing changes in the chat; every input is a fact of the journal that names its kind, so Duq behaves by what the signal is, and the stack has no message broker | done |
| `restart-resumes-turn` | A message Duq was answering when it restarted is answered after it starts, once, instead of being reported as a failed turn | done |
| `test-findings` | The Claude sign-in shows no token, an engine that cannot be reached is named in plain words, and a repeated install no longer says it has written | done |
| `messenger-commands` | Every command the owner sends in the messenger, a bare `/start` included, reaches Duq marked as a command, and Duq decides by itself whether to answer it | done |
| `owner-approval` | An action with consequences waits for the owner's explicit confirmation in the chat | done |
| `engine-switch` | One command on the server switches Duq to another engine in seconds, with no new sign-in | done |
| `engine-command` | The owner switches the engine from the chat: `/engine` shows the engine and a button for every other one, and a press switches | done |
| `external-connectors` | The owner tells Duq to connect an MCP server from a catalogue or by its address, confirms it with one button, and Duq uses its tools; servers without a sign-in and with a key | done |
| `connector-sign-in` | A connected MCP server that asks for OAuth is signed in to from the chat, as the MCP authorization specification says | done |
| `tool-discovery` | With more tools than a model chooses well among, Duq gives the model a search over them instead of every definition | done |
| `local-connectors` | An MCP server published as a package runs on the server in a container of its own and is connected like any other | done |
| `message-joins-turn` | A message sent while Duq works is taken into that work: a correction is followed, and one answer covers everything sent | done |
| `long-term-memory` | A fact from one conversation is available in another; a fact is removed on request | planned |
| `persona` | Duq speaks with a character of its own: it knows who it is, what it can do and what it is for, and says so in its own tone and in its owner's language | done |
| `task-tracker` | Large tasks live on a board the owner and Duq both see; Duq leads them to the end | done |

## Conversation

| ID | The user observes | Status |
|---|---|---|
| `voice` | Live full-duplex voice over `duq-node`, Telegram voice messages with modality choice, built-in speech tools, and internal ACP brain integration backed by `duq-voice` | done |
| `book-narration` | Puts a book into the Obsidian vault and gets it read aloud in Duq's voice: audio by chapter appears next to the book. Requires `notes` | planned |
| `images-and-files` | Sends a photo or a file and asks about it; receives files and images | done |
| `group-chats` | Duq takes part in a group chat when its owner addresses it | done |
| `channels-one-path` | Duq answers in every channel its owner has added, each through the one path: the channel the message came from gets the answer, the default channel the approval cards and the greeting | done |
| `rich-replies` | Buttons, polls, reactions, edits, pinned messages | done |
| `proactive-messages` | Duq writes first: reminders, a morning summary, things that need attention; the greeting of a new version comes from the signal that Duq came up on it, not from a request in the owner's voice | done |

## Tools

| ID | The user observes | Status |
|---|---|---|
| `notes` | Duq reads, searches, and writes the owner's Obsidian vault | done |
| `google-workspace` | Gmail, Google Calendar, Google Drive, Google Docs, and Google Sheets | done |
| `documents` | Duq produces documents, spreadsheets, and slides | planned |
| `information` | Weather, news, places, and location | planned |
| `music` | Spotify playback and library | planned |
| `smart-home` | State and control of home devices | planned |
| `shopping` | Search, orders, tracking, after-sale questions; a purchase only after approval | planned |
| `triggers` | "Do this at a time" and "do this when that happens" | done |
| `skills` | Duq follows a skill in the Agent Skills format | done |
| `delegated-tasks` | Duq hands a task to a system with its own agents and reports its outcome | done |

## Devices

| ID | The user observes | Status |
|---|---|---|
| `nodes` | Duq acts on machines where a node is installed: server, PC, phone | planned |
| `device-actions` | Duq runs commands, inspects windows, reads the screen, and performs desktop actions on a device while showing live guidance on Duck HUD and yielding immediately when the owner moves the mouse | done |
| `browser` | Duq operates a browser on the server or a paired device: opens sites, reads and sees pages, and clicks or fills forms | done |
| `client-interface` | `ClientService` served directly over HTTPS (Let's Encrypt TLS-ALPN-01 for IP and domain origins) as the single authenticated interface for Duq clients | done |
| `mini-app` | Telegram Mini App for managing connectors, keys, OAuth sign-in, tool states, engines, voice health, and paired nodes | done |
| `clients` | Android app, web chat, iOS app | planned |

## Operation

| ID | The user observes | Status |
|---|---|---|
| `journal-read` | Duq reads its own journal of past turns to see what happened and why | done |
| `connector-hardening` | Connected servers survive outages, body/timeout bounds, and untrusted payloads without stalling Duq | done |
| `telemetry` | The owner and Duq see what Duq does and where it fails | done |
| `evals` | A suite of behaviour tests measures how far Duq's answers drift from the expected ones, and a release that drifts further than the baseline is stopped | done |
| `engine-levels` | Nothing changes in the chat; the core and `duq engine` run `default`, `cheap`, and `strong` of the active engine concurrently behind the `engine` port | done |

## Self-development

| ID | The user observes | Status |
|---|---|---|
| `self-change` | A task on the board goes through spec, code, review, and release with the owner's approval; a separate system reached through `delegated-tasks` | done |
| `observation` | Duq notices its own failures and reports them to the owner | done |
| `releases` | A new version reaches the server only after the owner's confirmation; a separate system reached through `delegated-tasks` | planned |
