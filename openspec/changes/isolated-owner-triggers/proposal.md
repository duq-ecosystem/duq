# Proposal: isolated-owner-triggers

## Summary

Route personal owner triggers (default owner DM and owner private bot DM topics) into dedicated isolated `"trigger:<id>"` sessions instead of `"main"` or `"topic:<channel>:<address>"`, keeping every human owner conversation window 100% free of raw cron prompts and multi-step tool call traces while preserving full owner tool access (`isOwnerSession() == true`), `[owner language: <tag>]` propagation, independent `context.compacted` per trigger, and on-demand inspection from `"main"` or `"topic:*"` via the existing `journal` tool (`NewLookback`). Group and group-forum-topic triggers (`ChatKindGroup`) remain in `"group:<channel>:<address>"` (`ExternalGate`) where `journal` is quarantined so group participants can follow up on posted digests directly.

## Motivation

Executing personal owner triggers directly inside `"main"` (or `"topic:<channel>:<address>"`) polluted the owner's primary human conversation history with raw `[trigger ...]` prompts and verbose tool call/response parts, and risked joining concurrent owner messages into a running background cron turn. Expecting a human user to manually create separate Telegram topics to avoid history pollution violates Duq's human-first design. Isolating personal trigger execution into `"trigger:<id>"` sessions delivers only the clean final message to the target owner chat while recording the full execution trace in `events` for `journal` lookback whenever the owner asks a follow-up question.

## What is stored and what is deliberately absent

- **Stored in Postgres (`A-6`)**: Zero schema migrations, tables, secrets, or `.env.example` variables. Personal `kind: "trigger"` inputs store `"session": "trigger:<id>"` in `events.data` (`input.received`).
- **Deliberately absent**: No user-facing slash commands, no dynamic skill/trigger lists injected into tool descriptions, and no manual topic setup required from the user.

## Size budget

- `internal/agent`: +25..40 working lines, +120..180 test lines.
