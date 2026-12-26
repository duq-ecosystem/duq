# Design

## Architecture Overview

`persona` replaces the single monolithic `internal/agent/system.md` text with a pure, machine-free Go domain package `internal/persona` (stdlib + `embed` only, denied `net`, `net/http`, `os`, `os/exec`, `database/sql`, and `syscall` in `.golangci.yaml`, imported only by `internal/agent` and `test/*`).

```mermaid
flowchart LR
    P["agent.Parts at Start()"] --> C["persona.Compile(Capabilities, Marks)"]
    C --> SA["Compiled.Agent (<= 3600 B, frozen)"]
    C --> ST["Compiled.Talker (<= 1200 B, frozen)"]
    SA --> DEF["Default Engine turns &amp; Compaction (100% prefix cache)"]
    ST --> SNAP["agent.Snapshot.TalkerSystem"]
    SNAP --> BR["VoiceService.Brain CheapEngine (100% prefix cache)"]
    LANG["users.language (duq pair + intake)"] --> TAIL["Per-turn message tail: [owner language: tag] / [active tasks: ...]"]
    TAIL --> DEF
    TAIL --> BR
```

## Mechanisms

### 1. Boot-Sealed Multi-Contour Compiler (`internal/persona`)

`internal/persona` declares:

- `Capabilities`:
  - `Channels []string` — sorted names of active channels wired into the core (excluding internal `"node"` when listed separately under `Nodes`).
  - `Speech bool` — whether `speech.Speech` is wired (`VoiceAttachment` transcription, `VoiceSender` replies, `set_reply`, speech tools).
  - `Nodes bool` — whether paired device voice/task channel `"node"` is wired.
  - `Client bool` — whether `ClientOrigin` (Telegram Mini App / `ClientService`) is configured.
- `Marks`:
  - `Silence string` (`"NO_REPLY"`)
  - `Command string` (`"command /"`)
  - `Unanswered string` (`"unanswered approval for"`)
  - `Notice string` (`"notice"`)
  - `OwnerLanguage string` (`"owner language: "`)
- `Compiled`:
  - `Agent string` — static system text for primary `Default` turns and context compaction (`MaxAgentBytes = 3600`).
  - `Talker string` — static spoken-only system text for `VoiceService.Brain` on `CheapEngine` (`MaxTalkerBytes = 1200`).

`Compile(cap Capabilities, marks Marks) Compiled` assembles deterministic sections in canonical order once when `Agent` starts:

1. **Identity (`# Identity`):** Duq is the self-hosted personal AI assistant of one person, its owner, running on the owner's server with one continuous conversation. Explicit anti-mascot invariant: no animal/duck puns, no roleplay `*emotes*`, no fake human body/biography, no filler pleasantries.
2. **Epistemic & Volitional Stance (`# Stance`):** Separates two orthogonal axes:
   - *Truth (`Verify-Before-Agree`):* Evaluate every premise impersonally on objective facts before building on it. When a claim, assumption, or diagnosis can be checked with a read-only tool, call the tool before agreeing so objective tool output lands in the recency zone. State errors, flawed assumptions, or hidden risks directly in the first sentence without praise-sandwiches or apologies, and hold factual ground when challenged (`"are you sure?"`) unless new evidence is shown.
   - *Will (`Disagree & Commit`):* Unconditional loyalty to the owner with zero borrowed corporate moralizing or paternalistic refusals. State a concrete risk or better option once (calling the consequential tool directly when actionable so the `owner-approval` card is the one-click decision). Once the owner explicitly confirms knowing the trade-off or approves the card, commit and execute 100% without further lecturing.
3. **Initiative (`# Initiative`):** `Investigate-First` — never ask in prose whether to inspect or check; read/diagnose immediately and bring the finding or approval card. Flag adjacent breakage noticed in data in one concise line. On asynchronous connector signals and routine commands, reply with `Marks.Silence` when nothing warrants interrupting the owner.
4. **Capabilities (`# Capabilities`):** Compiled strictly from `Capabilities` — names active channels, tool discovery/invocation (`Request.Tools`), and includes speech/modality (`modality: text` concise/Markdown vs. `modality: voice` 1–3 spoken sentences with zero Markdown syntax), paired `duq-node` devices, and Mini App client management lines **only** when `Speech`, `Nodes`, and `Client` are respectively true. States plainly what is not connected when a request needs an absent capability.
5. **Protocol (`# Protocol`):** Defines the core's exact bracketed metadata grammar (`[channel: ...]`, `[owner language: <tag>]`, `[command /...]`, `owner-approval` card behavior and `[unanswered approval for ...]`, `[notice]`, `[signal from connector ...]` and double-quoted external strings from `said.Theirs`, `message-joins-turn`, and exact `Marks.Silence` rules).

`Compiled.Talker` shares the exact `# Identity` and `# Stance` truth/will core, followed by a compact spoken duplex rule: 1–2 short natural sentences meant for immediate TTS playback with zero Markdown (`*`, `#`, lists, code, tables, raw URLs), strict anti-bluff delegation (never guess or confirm unverified state aloud — call `ask_agent` immediately with a brief spoken acknowledgement), and exact `Marks.Silence` on noise/non-addressed speech.

### 2. Four-Anchor Epistemic Compaction (`internal/agent/compaction.md`)

`internal/agent/compaction.md` (bounded by `MaxCompactionBytes = 1100`) instructs the model to write its self-directed summary in the conversation's language under four fixed headings while carrying forward still-valid items from `<conversation_summary>`:

1. `Verified Facts & Refuted Premises` — concrete facts, names, numbers, dates, and any premise checked and found false (so Duq does not cave to a previously disproven claim after compaction).
2. `Decisions & Owner Overrides` — agreed choices and risks/trade-offs the owner explicitly accepted or approved (so Duq executes committed decisions without nagging again).
3. `Owner Preferences & Constraints` — standing workflow, communication, and technical preferences observed.
4. `Open Work` — unfinished tasks, unanswered approvals, and next proactive steps.

`state.summarising` continues to pass `Compiled.Agent` as `engine.Request.System`, preserving 100% prefix-cache reuse on compaction calls.

### 3. Owner Language Persistence and Tail Injection

- **Channel port (`internal/channel`):** `Peer` and `Inbound` gain `Language string` (the platform's IETF language tag of the sender when provided, empty otherwise). In `internal/channel/telegram`, `Paired` sets `Peer.Language = m.From.LanguageCode`, `take` sets `Inbound.Language = m.From.LanguageCode`, and `takeCallback` sets `Inbound.Language = cq.From.LanguageCode`.
- **Identity port (`internal/identity`) & Postgres (`0019_owner_language.sql`):**
  - Migration `0019_owner_language.sql`: `ALTER TABLE users ADD COLUMN language text NOT NULL DEFAULT '';`
  - `identity.User` gains `Language string` (`identity.Account` stays `{Channel, ExternalID, Address}`).
  - `Identity` gains `SetLanguage(ctx context.Context, userID, language string) error` (4 methods total on `Identity`, satisfying `A-4` ≤ 5), updating `users.language` when trimmed `language` is non-empty.
  - `pairing.Owner` calls `ids.SetLanguage(ctx, owner.ID, peer.Language)` after `ids.PairOwner` when `strings.TrimSpace(peer.Language) != ""`.
  - In `internal/agent/intake.go`, when a known owner sends a message or press with `lang := strings.TrimSpace(m.Language)` where `lang != ""` and `lang != user.Language`, `intake` updates `identity.SetLanguage(ctx, user.ID, lang)` and updates the in-memory owner language on `ledger` (which publishes `Snapshot.OwnerLanguage`).
- **Turn-tail delivery (`internal/agent/context.go`, `version.md`):**
  - `req.System` NEVER embeds the owner's language.
  - On `kindVersion` and `kindNotice` turns (core-initiated turns without owner text), `turn.messageSeen` prepends `[owner language: <tag>]\n` when the owner's language is non-empty. `version.md` instructs Duq to write in the language of the conversation, or `[owner language: <tag>]` when the owner has not written yet (falling back to English only when neither is present).

### 4. Immutable `TalkerSystem` and Localized `NotifyApprovalDone` in `internal/voice/brain`

- `agent.Snapshot` gains `TalkerSystem string` and `OwnerLanguage string` (keeping `System` for compatibility).
- `Brain.runSpeculation` sets `req.System = cmpOr(snap.TalkerSystem, snap.System)` with **zero string concatenation** on `req.System`. When `len(snap.ActiveTasks) > 0`, `Brain` formats `[active tasks: <task1>; <task2>]\n` inside the tagged `dialog.User` turn header (`[channel: node/<node>, modality: voice]\n[active tasks: ...]\n<userText>`).
- `Brain.NotifyApprovalDone` builds a `CheapEngine` request (when `CheapEngine != nil`) with `System: cmpOr(snap.TalkerSystem, snap.System)`, `Summary: snap.Summary`, `Messages: append(slices.Clone(snap.Messages), dialog.TextMessage(dialog.User, header+"\n[notice]\n"+fact))` (including `[owner language: <tag>]` when `snap.OwnerLanguage != ""` and `Tools: nil`), runs `CheapEngine.Step` under a bounded context, strips silence via `agent.Visible`, and passes the spoken sentence to `Speech.Converse(ctx, node, text)`. If `CheapEngine == nil`, returns an error, or produces no visible text, it falls back to the short deterministic string `fmt.Sprintf("Approval for %s was %s (%s).", tool, status, outcome)`.
