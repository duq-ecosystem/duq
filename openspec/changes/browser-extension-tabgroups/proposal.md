# Proposal: Browser Extension Bridge & `"Duq"` Tab-Group Isolation on Desktop Nodes

## Why

When operating a browser on a desktop node (`duq-node`) where the owner already has their personal Google Chrome open without `--remote-debugging-port`, defaulting to `browser.ModeManaged` spawns a separate second Chrome window under an isolated profile instead of working inside the owner's open browser.

## What Changes

- Upgrade `github.com/duq-ecosystem/cua` to `v0.4.5`, providing the embedded Manifest V3 `Duq Browser Bridge` extension (`chrome.debugger` CDP 1.3 + `chrome.tabGroups` yellow `"Duq"` tab group isolation matching `--duq-yellow` `#FACC15` and `--duq-bg` `#09090B` in `docs/design-system.md`), authenticated loopback `ExtensionBridge`, `browser.ModeAuto` 3-tier resolution (`ExtensionBridge` -> `CDPEndpoint` / `DevToolsActivePort` -> `ModeManaged`), clean `Engine.EndSession` detachment of `chrome.debugger` and in-page presence DOM on tabs left open for the owner, MCP `to_ref` drag schema support, cross-platform browser/Linux/Windows punctuation key chord parity (resolved against base Latin XKB Group 0 for X11 `Control`/`Alt`/`Super` accelerators), and lossless bilingual X11 `TypeText` across Latin and Cyrillic XKB groups.
- Default `pkg/node/local` to `browser.ModeAuto` on headed desktop nodes when `DUQ_NODE_BROWSER_MODE` is unset while preserving headless `browser.ModeManaged` when no display is present.
- Automatically unpack the MV3 extension (with Duq `#09090B` / `#FACC15` brand toolbar icons) to `<UserConfigDir>/duq-node/chrome-extension`, register `com.duq.cua_browser.json` Native Messaging host manifests for Chrome, Chromium, Brave, and Edge on `duq-node` startup and `duq-node install`, and add the `duq-node browser-bridge` Native Messaging stdio subcommand.
