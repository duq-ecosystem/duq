# Design: Unified Voice Pipeline

## 1. gRPC `VoiceService.Brain` replaces ACP

`P-1` (`cmd/duq`) already dials `P-7` (`duq-voice`) over the private `voice` Docker network via `DUQ_VOICE_ADDR` (`voice:9094`). `VoiceService.Brain(stream BrainCommand) returns (stream BrainEvent)` runs over that single gRPC channel, eliminating `DUQ_VOICE_ACP_ADDR` (`:9093`), `DUQ_VOICE_BRAIN_TRANSPORT`, `DUQ_VOICE_BRAIN_ADDR`, and `internal/voice/acpserver`.

`internal/voice/brain.Brain.Run(ctx)` maintains the bidirectional stream with exponential backoff reconnect (`100ms` -> `5s`).
- On `BrainEvent` with `user_text != ""`: cancels any prior in-flight `CheapEngine` speculation for `ev.Node`, builds a request from `Snapshot()` (`Messages` + `[channel: node/<node>, modality: voice]\n<user_text>`, `ActiveTasks` appended to `System` when non-empty) and a local `ask_agent` tool that calls `EnqueueTask(ctx, ev.TurnId, ev.Node, task)`, and sends `BrainCommand{TurnId, Node, Text}` if not canceled. Canceled speculations never call `CommitTalk`.
- On `BrainEvent` with `playback_finished == true`: records `lastActiveNode` and calls `CommitTalk` with `played_text` and `interrupted`.
- `NotifyApprovalDone(ctx, tool, approved, outcome)` calls `speech.Converse(ctx, lastActiveNode, prompt)` if a node was recently active.

## 2. `internal/channel/node` replaces `internal/channel/voice`

`internal/channel/node` implements `channel.Channel` with `Name() == "node"`.
- `Enqueue(ctx, id, nodeName, text)` queues `channel.Inbound{ID: id, Sender: "owner", Address: nodeName, Text: text}` for `Receive`.
- `Send(ctx, address, text, part)` returns `(false, nil)` for `part > 0`, and otherwise calls `speech.Converse(ctx, address, text)`. If `speech == nil` or `!started`, it logs and returns `(false, nil)` so an offline node never triggers `send.failed`.
- `cmd/duq` wires `nodechannel.New(cfg.speech, s.log)` directly into `agent.Parts.Channels` (not `registry.Adapters`), because `"node"` has no credential in `secrets` and no row in `channel_accounts`.

## 3. Strict Completion-Time Chronology in `internal/agent`

Previously, `(*state).start` pushed the turn's user message into `s.context` immediately. When a `kind="talk"` turn committed concurrently while a `Default` turn was running, `s.context` ended up with `[Default user, Talk user, Talk assistant, Default assistant]` and `compact` (`e.turn <= d.Through`) could delete out-of-order entries.

Now:
- `turn` holds `messages []dialog.Message` and `talkGenAtStart uint64`.
- `start` sets `t.talkGenAtStart = s.talkGen` and buffers `t.messageSeen()` (or `t.approvalNotice()`) in `t.messages`.
- `joined` appends `t.messageSeen()` to `target.messages`.
- `reply` atomically appends `t.messages` followed by `d.Message` to `s.context`, then clears `t.messages`. If `d.Level == "cheap"` or `t.input.Kind == kindTalk`, `s.talkGen++` and `s.session = ""`. Otherwise, `s.session = d.Session` only if `d.Engine == s.engine && t.talkGenAtStart == s.talkGen`.
- `finish` with `t.failure != "" && t.started` flushes `t.messages` before `s.tell(t, ...)`.
- `request(seq)` returns `s.context` messages plus `t.messages` for `t := s.turn(seq)`.
- `summarising` and `compact` operate in `s.context` slice order (`s.context = s.context[lastIdx+1:]` where `lastIdx` is the last index with `turn == d.Through`).

## 4. Explicit Source Tags

`messageSeen()` prepends a source header for `kindMessage` and `kindTalk`:
- `t.input.Node != ""` or `t.input.Channel == "node"`: `[channel: node/<node>, modality: voice]\n`
- `t.input.Modality == "voice"`: `[channel: <channel>, modality: voice, reply_modes: text,voice]\n`
- `t.input.Channel != ""`: `[channel: <channel>, modality: text]\n`

Followed by `[command /<cmd>]\n` (if any), `[notice]\n` (if `kindNotice`), and `t.input.Message.Text()`.

## 5. Speech Tools & `SendAudio`

`speech.WithAudioSender` / `speech.SendAudio` allow `voice_synthesize` (`send_to_channel: true`) to send synthesized `ogg_opus` audio directly to the current `channel.VoiceSender` turn channel, as well as reading `input_path` and writing `output_path`. `voice_transcribe` adds `file_path` (with extension-based MIME detection) and `output_path`.
