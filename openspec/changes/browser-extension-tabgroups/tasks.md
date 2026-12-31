# Tasks: Browser Extension Bridge & `"Duq"` Tab-Group Isolation

- [x] 1.1 Upgrade `github.com/duq-ecosystem/cua` to `v0.4.4` with embedded MV3 extension, `chrome.tabGroups` isolation, `ExtensionBridge`, Native Messaging helpers, and `browser.ModeAuto`.
- [x] 1.2 Update `pkg/node/local` (`NewBrowser`, `InstallBrowserExtension`, `ServeBrowserBridge`) to default headed desktop sessions to `browser.ModeAuto` and isolate synthetic `env` lookups from host `os.UserConfigDir`.
- [x] 1.3 Wire `duq-node browser-bridge` and automatic extension/native-host setup in `cmd/duq-node` (`main.go`, `outside.go`, `commands.go`, `node.go`) and cover with unit and spec tests.
