## Decisions

Each is a finding of `full-scan-2026-12-21/result6.md` and `result7.md` in the process directory; the executor
reads the finding and the place whole, and stops and reports when a place is not as described. Findings about
`internal/engine/native`, the engine port and `internal/engine/remote` belong to other changes and are not touched.

- **D-1** (result7 F6, F13, F14) `process.Timed` gets the tests of the two scenarios and of a stop that fails, on
  `testing/synctest`. The standard error of a runtime is read by `bufio.Reader.ReadString`, with no bound of a
  line. `Exited` is deleted if still present.
- **D-2** (result6 F28) The frame both adapters repeat (the configuration, the kept process, the bridge, the flag
  `closed`, `Step` through `Timed`, the preparation of a step's tools, the stop, "the running process or a new
  one") lies once in `internal/engine/process` as a type an adapter is built on, given the vendor's part as an
  interface of the smallest size that serves both. The executor writes the interface from what the two adapters
  really differ in, and stops and reports if the common type would be longer than the two copies it replaces.
  `runtime` of antigravity holds its `mcpConfig`, not a copy of its fields.
- **D-3** (result7 F9, F10, F11, F16; minor) The bridge: the failure of a step lies in the step's state; one
  `Taken()` gives the parts and the error; the end of a step is one function named for it (or the function `Offer`
  returns). The state of a step with its HTTP handler is apart from the start of the listener, so the tests go
  through `Offer` and `Taken` and no test calls `setStep`, `handler()` or `err()`. `normalizeSchema` is named for
  what it checks, without the clone. The server's version is `version.Version()`. The branch `provider == nil`
  that cannot be reached is deleted.
- **D-4** (result7 F7, F8, F15; minor) `claude`: the session identifier is `uuid.NewString()`; the control
  sequences of the screen are read by the decoder of `github.com/charmbracelet/x/ansi` if its API gives them (the
  executor reads the library first; if not, the hand-written reader stays and the report says why); the directory
  name `claude` is written once; each error is declared where it arises; the process is started with a value, not
  six positional parameters; the screen's lines are worked on as runes, with no regular expression per character;
  `command` builds the command and nothing else; the method `process` is renamed beside the package `process`.
- **D-5** (result6 F27, F29, F30, F31) `antigravity`: the template is parsed once at the package's level;
  `mcpServers`, `allowsTool`, `selectOption` have comments. `allowsTool` keeps its four forms until the form the
  runtime sends is observed on the production installation: that is the change `antigravity-facts`, not this one.
- **D-6** (result8 F-7, F-8) `transcript`: the branch for a message without tool parts is deleted; the two kinds
  of tool part have a case each. Its tests drop the unused provider, and the test of two behaviours becomes two.
- **D-7** (result6 F10, F12, F26) `credentials`: the parameter that shadows the package is renamed; both
  constructors return the same kind; the store's test checks the row's name and that another row is untouched,
  once. `dialog`: tests of `Text`, `HasToolParts`, `TextMessage` under their names; the stored JSON compared with
  its exact string in one assertion.
- **D-8** Tests (result6 F9; result7 F23, F29, F30, F32, F33): one test of the Claude CLI's flags, of the branch
  "the MCP flags are there exactly when a configuration is given"; `TestAgentFileAndMCPServersReflectToolsPresence`
  becomes the test of the agent file alone; the test that serialized the ACP library's requests asserts
  `sessionMeta`; `TestCallToolRunsProviderRecordsPartsAndClearsStep` is split by behaviour; one `awaiting` process
  of the tests for both packages; tests are named by what they show.
