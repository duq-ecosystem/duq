# Proposal

## Why

Duq's temporary system text (`internal/agent/system.md`) is a single unstructured 26-line protocol paragraph with zero character, zero capability self-awareness, and zero epistemic or spoken-register discipline. Because Duq strips all vendor system prompts and built-in tools (`A-11`) and shares one continuous conversation across `claude`, `antigravity`, and `native` (`/engine`) as well as across text channels and live full-duplex device audio (`VoiceService.Brain` on `CheapEngine`), leaving identity and behavioral priors unspecified causes three concrete defects:

1. **Multi-engine fracture and multi-turn sycophancy:** Each engine falls back to its own raw RLHF clerk persona, folding under owner pressure on false premises (`FlipFlop` / `Recency Zone` compliance) or lecturing with borrowed corporate disclaimers, while unstructured compaction (`internal/agent/compaction.md`) erases both refuted premises and explicit owner risk overrides.
2. **Dead tokens and broken prefix caches in live voice:** `VoiceService.Brain` (`internal/voice/brain/brain.go`) sends the full chat protocol prompt to the sub-200 ms `CheapEngine` talker, dynamically appends `Active background tasks` to `req.System` (invalidating the 90–95% `prompt-cache` prefix and forcing CLI runtime restarts whenever background tasks appear or finish), and announces completed approvals in hardcoded English (`"Approval for %s was %s (%s)."`).
3. **Lost owner language on fresh installations:** Telegram sends `From.LanguageCode` during `duq pair` and on inbound updates, but `channel.Peer`, `channel.Inbound`, and `identity` discard it, causing the first `version-greeting` on a new installation to fall back to English before the owner's first message.

## What Changes

- **Add `internal/persona` (stdlib-only, machine-free persona compiler):** Replaces temporary `internal/agent/system.md` with `persona.Compile(Capabilities, Marks) Compiled`, producing two boot-sealed, 100% immutable system contours enforced by UTF-8 byte budgets in CI (`Compiled.Agent` ≤ 3,600 bytes for `Default` turns and compaction; `Compiled.Talker` ≤ 1,200 bytes for `CheapEngine` live voice). Compilation omits unwired capability blocks (`Speech`, `Nodes`, `Client`) so zero dead instructions are sent, while encoding Duq's calm functional character (zero mascot gimmicks or roleplay), orthogonal **Truth vs. Will (`Disagree & Commit`)** rules with third-person premise evaluation and **`Verify-Before-Agree`** read-only tool checks, **`Investigate-First`** proactivity, and written (`modality: text`) vs. spoken (`modality: voice`, zero Markdown) output registers.
- **Upgrade `internal/agent/compaction.md` to 4-anchor epistemic compaction (≤ 1,100 bytes):** Preserves `Verified Facts & Refuted Premises`, `Decisions & Owner Overrides`, `Owner Preferences & Constraints`, and `Open Work` under the identical `Compiled.Agent` `req.System` prefix so compaction calls hit the conversation's `prompt-cache` while preventing post-compaction sycophancy or repeated warnings on accepted risks.
- **Persist owner language from pairing without mutating `req.System`:** Add `Language string` to `channel.Peer`, `channel.Inbound`, `identity.Account`, and `identity.User`, add `SetLanguage(ctx, userID, language)` to `identity.Identity` (`A-4`: 4 methods ≤ 5), and add `0019_owner_language.sql` (`ALTER TABLE users ADD COLUMN language text NOT NULL DEFAULT ''`). Populate `Language` from `From.LanguageCode` in `internal/channel/telegram`, persist it in `PairOwner` and on inbound owner updates in `intake`, and inject `[owner language: <tag>]` only in core-initiated turn messages without owner text (`kindVersion`, `kindNotice`) and `Snapshot.OwnerLanguage`.
- **Keep `Talker` `req.System` immutable and localize `NotifyApprovalDone` in `internal/voice/brain`:** Run `CheapEngine` speculations against `Snapshot.TalkerSystem`, move `ActiveTasks` out of `req.System` into the per-turn user message header (`[active tasks: ...]`), and generate short spoken `NotifyApprovalDone` announcements via `CheapEngine` in the owner's language before `Speech.Converse` (falling back to a short plain notice if `CheapEngine` is unset or fails).
- **What is stored and what is deliberately absent:** Stores only `users.language` (`text NOT NULL DEFAULT ''`) in Postgres. Deliberately absent are any new database tables, any new `.env` variables, any external templating DSL or JSON personality schema, any numeric trait sliders, and any second long-term memory store ahead of `long-term-memory` (`A-20`).

## Capabilities

### New Capabilities

- `persona`: Boot-sealed multi-contour functional persona compiler (`internal/persona`), orthogonal Truth vs. Will (`Disagree & Commit` + `Verify-Before-Agree`) behavioral contract, `Investigate-First` proactivity, modality registers, and strict byte-budget and prefix-cache invariants across engines.

### Modified Capabilities

- `chosen-silence`: The silence marker `NO_REPLY` is embedded into `Compiled.Agent` and `Compiled.Talker` by `internal/persona` in place of `internal/agent/system.md`.
- `context-compaction`: `internal/agent/compaction.md` enforces four structured epistemic anchors within a 1,100-byte budget under the unchanged `Compiled.Agent` system prefix.
- `owner-identity`: `channel.Peer`, `channel.Inbound`, and `identity` (`users.language` via `0019_owner_language.sql` and `SetLanguage`) capture and persist the owner's platform language tag from pairing and inbound updates.
- `version-greeting`: Core-initiated `version` and `notice` turns carry `[owner language: <tag>]` in the turn message when the owner's language is known, greeting the owner in their language from the first start without mutating `req.System`.
- `voice`: `VoiceService.Brain` uses `Snapshot.TalkerSystem`, moves `ActiveTasks` into the per-turn message header instead of mutating `req.System`, and speaks `NotifyApprovalDone` through `CheapEngine` in the owner's language.

## Impact

`internal/persona`, `internal/agent` (removing `system.md`, updating `compaction.md`, `version.md`, `agent.go`, `context.go`, `intake.go`, `ledger.go`), `internal/channel`, `internal/channel/telegram`, `internal/identity`, `internal/identity/postgres`, `internal/identity/identitytest`, `internal/pairing`, `internal/migrations` (`0019_owner_language.sql`), `internal/voice/brain`, `.golangci.yaml`, `docs/capabilities.md`, `docs/architecture.md`, and `AGENTS.md`. All unit and integration checks remain strictly within the two-minute CI limit.
