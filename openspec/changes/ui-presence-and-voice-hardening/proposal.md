# Proposal: UI Session Presence, Two-Phase Pointer Guard, Continuous Cross-Domain `ui_task`, and Cross-Device Voice Verification

## Why

Live production testing on `laptop` (`Ubuntu 24.04` X11 + `PipeWire` AEC + `Google Chrome 158`) exposed four concrete UX and reliability gaps:

1. **Cross-device speaker verification false rejections (`DUQ-54` regression)**: `BareVoiceSession` ran `SherpaSpeakerVerifier` (`3D-Speaker CAM++`) on the full `GtcrnDenoiser`-processed utterance buffer including up to `1.8s` of trailing silence against a `0.42` cosine threshold enrolled from a raw mobile Telegram `.ogg` voice note, rejecting valid owner speech (`0.292..0.307`, or `0.106` with trailing silence) and returning to `HUD_PHASE_IDLE` with no HUD explanation.
2. **Fleeting UI presence**: `Duck HUD` only displayed `ACTING` during individual `300ms` `ScreenAct`/`BrowserAct` batches and collapsed while the model reasoned between steps, had no monitor-level computer-use frame (especially when the HUD chat drawer was already expanded), and did not mark operated headed browser tabs.
3. **Hair-trigger `12px` mouse abort**: `HudServer` and `cua/desktop` aborted `ScreenAct` on `12px` of accidental pointer vibration instead of distinguishing accidental bumps from intentional human takeover.
4. **Chunked thinking pauses & cross-domain fallback**: `ui_task` yielded a cold engine chunk every `3` tool calls (`chunkToolBudget = 3`) and restricted `domain` to `"browser"` or `"screen"`, forcing cross-app workflows (e.g., browser to native desktop editor) onto the heavy primary conversation turn.

## What Changes

- **`voice` (`voice/src/duq_voice/`)**:
  - Track voiced pre-denoiser raw PCM alongside voiced denoised PCM in `BareVoiceSession`, trim silent `20ms` frames in `SherpaSpeakerVerifier.extract_embedding`, set default `DUQ_VOICE_SPEAKER_THRESHOLD` to `0.25`, verify against voiced raw and voiced denoised candidates, and emit `HudState(phase=HUD_PHASE_IDLE, status_text="Voice filtered (speaker mismatch)")` when rejected.
- **`device-actions` & `browser` (`cua v0.3.0`, `internal/node/host`, `internal/node/voice`, `pkg/node/local`, `internal/ui/tools`, `internal/persona`)**:
  - Upgrade `github.com/duq-ecosystem/cua` to `v0.3.0`: delegate desktop pointer kinematics solely to `cua/desktop`'s two-phase guard (`<=48px` jitter filter, `1.5s` quiet soft-pause auto-resume via `Hooks.OnPause`, instant hard takeover on physical mouse button click or `>4.5s` sustained motion) while keeping `HudServer` `stop_act` / `Esc×2` instant.
  - Hold a persistent `ActStateWorking` UI-session lease (`DefaultActSessionHold = 12s`) in `HudServer` across multi-step UI operations, render `ActStatePaused` during soft pause, end browser session hold immediately when a task browser tab closes, and display a native `4px` click-through screen border (`GTK_WINDOW_POPUP` strips on Linux, `WS_EX_TRANSPARENT | WS_EX_LAYERED | WS_EX_NOACTIVATE` strips on Windows) whenever a UI session is active (including when the HUD drawer is expanded).
  - Configure headed node browsers with `PresenceLabel: "Duq"` and `PresenceColor: "#F59E0B"` (`cua/browser` closed-Shadow-DOM viewport frame + badge, hidden during `Vision: true` screenshots and excluded from `AXTree`).
  - Raise default `ui_task` `chunkToolBudget` from `3` to `12`, add `domain="all"` offering both `browser_*` and `screen_*` tools on the pinned target, and add a concise `ui_task` delegation rule to `internal/persona/agent.md`.

## Impact

- Affected specs: `voice`, `device-actions`, `browser`.
- Affected packages: `voice/src/duq_voice`, `internal/node/host`, `internal/node/voice`, `pkg/node/local`, `internal/ui/tools`, `internal/persona`, `cmd/duq-node`.
- No proto, database schema, or environment variable breaking changes; CI/CD remains well under `3m00s`.
