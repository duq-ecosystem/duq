# Design: Browser Extension Bridge & `"Duq"` Tab-Group Isolation

## Architecture

1. **Boundary preservation (`A-3`, `only-cua`)**:
   - All CDP relay, MV3 extension embedding, `chrome.tabGroups` color mapping (`#FACC15` -> `"yellow"`, matching `--duq-yellow` in `docs/design-system.md`), and Native Messaging stdio framing live in `github.com/duq-ecosystem/cua/browser`.
   - In `duq`, only `pkg/node/local` imports `cua/browser` (`InstallBrowserExtension`, `ServeBrowserBridge`, `NewBrowser`), atomically replacing unpacked `icons/icon-{16,32,48,128}.png` with Duq `#09090B` / `#FACC15` brand icons while keeping `manifest.json` and `ExtensionID` deterministic; `cmd/duq-node` wires them through `outside` (`installBrowserBridge`, `serveBrowserBridge`, `openBrowser`) and exposes `duq-node browser-bridge`.
2. **Hermetic environment & unit tests (`A-14`)**:
   - When a non-nil `env` lookup function is supplied, `pkg/node/local` derives host configuration directories strictly from `env` (`XDG_CONFIG_HOME`, `HOME`, `APPDATA`, `LOCALAPPDATA`, `USERPROFILE`) without falling back to `os.UserConfigDir`, preventing unit tests from touching real host directories or opening loopback listeners.
3. **Personal-tab isolation & session cleanup**:
   - The MV3 Service Worker reuses the user's last-focused normal Chrome window, places agent-created tabs into an uncollapsed yellow `"Duq"` `chrome.tabGroups` group (rendered by Chrome as a yellow pill with dark text matching `--duq-yellow` / `--duq-on-yellow` in `docs/design-system.md`), and restricts `Target.getTargets`, `attachToTarget`, and `closeTarget` strictly to tabs inside the `"Duq"` group so personal tabs are never snapshotted during `ui_task` prefetch or closed.
   - When `BrowserTabs(EndSession: true)` concludes a `ui_task`, already-opened `cua/browser` engines call `Engine.EndSession` (without opening an idle engine) to remove `#__cua_presence_host` and detach active CDP target sessions (`chrome.debugger.detach`), leaving any tabs intentionally kept open for the owner free of Chrome's debugging infobar and presence border until a future `ui_task` re-attaches.
