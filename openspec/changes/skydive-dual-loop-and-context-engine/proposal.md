# Proposal: SkyDive Dual-Loop UI Execution & 1M Context Engineering

## Why

Live acceptance testing of voice-driven Computer Use on `laptop` exposed two compounding server-side bottlenecks (`75.7s` total latency on a simple calculator task):
1. **Artificial 191 KB context cap + synchronous blocking compaction (`45.1s`):** `internal/engine/antigravity` capped the entire conversation context to a single ACP `Prompt` payload (`191,589` bytes instead of Gemini 4's `1,000,000`-token window), while raw historical tool outputs bloated `KeepTurns=10` to ~150 KB and synchronous compaction ran on `default` (`gemini-4-neon-high`, `8,191` output tokens) in the hot path of live user turns.
2. **Multi-hop LLM bureaucracy + homemade UI chunking loop (`30.6s`):** Voice UI commands bounced through four sequential LLM hops (`Brain -> default -> node_exec -> default -> ui_task -> default -> node_exec`), while `internal/ui/tools/task.go` implemented a custom multi-chunk re-prompting state machine with a `ui_finish` pseudo-tool, cold blind discovery round-trips (`screen_windows` + `screen_snapshot` costing `4.5s`), and a wasted post-`ui_finish` round-trip (`2.3s`).

## What Changes

- **Full 1M Model Window + Observation Masking (`internal/models`, `internal/engine/antigravity`, `internal/agent`):** Declare `1,000,000` context / `65,536` output windows for Gemini 4 models in `models.json` and use `adapter.Window.RequestBytes` in `antigravity` (chunking cold fresh-session ACP `Prompt` seeding at `191,589` bytes per RPC). Apply **Observation Masking** in `state.request` so raw `ToolResponse` payloads stay verbatim on the current turn and latest 2 completed turns while bulky (`>512` B) older tool outputs are masked with a compact UTF-8 preview and journal pointer.
- **Asynchronous Background Watermark Compaction (`internal/agent`, `cmd/duq`):** Run idle post-delivery compaction on `CompactEngine` (`Engines[models.Cheap]`) with a concise `<= 1,200`-word summary budget whenever active context crosses the `75%` high watermark (`CompactWatermark`), keeping live user turns non-blocking.
- **Pre-Seeded Single-Step Native MCP UI Executor (`internal/ui/tools`, `internal/node/host`, `cmd/duq`):** Replace the custom multi-chunk re-prompting loop and `ui_finish` pseudo-tool in `task.go` with one native `CheapEngine.Step` over a uniform warm MCP tool schema (`browser_*`, `screen_*`, and target-pinned `host_exec`), concurrently prefetching (`errgroup`) the initial first frame (`ScreenWindows` + focused `ScreenSnapshot` and/or `BrowserTabs` + active `BrowserSnapshot`) in Go before `Step`, auto-capturing newly spawned windows on `host_exec(background=true)`, and auto-closing temporary opened tabs on return.
- **Dual-Loop Voice Plane + Direct UI Plane (`internal/voice/brain`, `cmd/duq`):** Bound `Brain`'s live talker context to a compact sliding conversational tail (`<= 8` messages + summary) with warm per-node `CheapEngine` `Session` reuse, and expose `ui_task` directly in `Brain` alongside `ask_agent` so device UI commands execute immediately in parallel with spoken latency-masking acknowledgement (`3` warm `models.Cheap` pool slots).

## Capabilities

### Modified Capabilities
- `context-compaction`: Full model window measure across all adapters (with chunked cold ACP replay), Observation Masking of historical bulky tool outputs, and asynchronous post-turn high-watermark compaction on `CheapEngine`.
- `browser`: Single native `CheapEngine.Step` `ui_task` with `errgroup` pre-seeded first frame, uniform warm tool schema, and automatic tab cleanup without `ui_finish`.
- `device-actions`: Pre-seeded desktop first frame, target-pinned `host_exec` with automatic post-launch window snapshot, and immediate human-takeover termination.
- `voice`: Dual-loop `VoiceService.Brain` with sliding conversational tail, warm per-node session reuse, and direct parallel `ui_task` execution and spoken completion.

## Impact

- `internal/models/models.json`, `internal/engine/antigravity/{antigravity,runtime}.go`
- `internal/agent/{agent,compaction.md,context,events,turns}.go`
- `internal/ui/tools/{tools,task}.go`, `internal/node/host/actions.go`
- `internal/voice/brain/brain.go`, `cmd/duq/{core,engine}.go`
