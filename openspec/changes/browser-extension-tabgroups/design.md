# Design: Browser Extension Bridge & `"Duq"` Tab-Group Isolation

## Architecture

1. **Boundary preservation (`A-3`, `only-cua`)**:
   - All CDP relay, MV3 extension embedding, `chrome.tabGroups` color mapping (`#F59E0B` -> `"orange"`), and Native Messaging stdio framing live in `github.com/duq-ecosystem/cua/browser`.
   - In `duq`, only `pkg/node/local` imports `cua/browser` (`InstallBrowserExtension`, `ServeBrowserBridge`, `NewBrowser`); `cmd/duq-node` wires them through `outside` (`installBrowserBridge`, `serveBrowserBridge`, `openBrowser`) and exposes `duq-node browser-bridge`.
2. **Hermetic environment & unit tests (`A-14`)**:
   - When a non-nil `env` lookup function is supplied, `pkg/node/local` derives host configuration directories strictly from `env` (`XDG_CONFIG_HOME`, `HOME`, `APPDATA`, `LOCALAPPDATA`, `USERPROFILE`) without falling back to `os.UserConfigDir`, preventing unit tests from touching real host directories or opening loopback listeners.
3. **Personal-tab isolation**:
   - The MV3 Service Worker reuses the user's last-focused normal Chrome window, places agent-created tabs into an uncollapsed orange `"Duq"` `chrome.tabGroups` group, and restricts `Target.getTargets`, `attachToTarget`, and `closeTarget` strictly to tabs inside the `"Duq"` group so personal tabs are never snapshotted during `ui_task` prefetch or closed.
