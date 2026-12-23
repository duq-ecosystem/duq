# Design: entity-outside-text

- `func (c *Channel) command(m *telego.Message) (name string, words []string)`:
  - Iterates `m.Entities` looking for `e.Type == telego.EntityTypeBotCommand && e.Offset == 0`.
  - If `e.Length < 1 || e.Length > len(u)`, logs `c.log.Error("telegram entity outside its text", "chat", m.Chat.ID, "message", m.MessageID)` and returns `"", nil`.
  - Otherwise extracts `name` and `words` as before.
- `Channel.take` calls `c.command(m)` and returns `accept(...)` directly, with a comment stating that `accept` is its one source of errors.
- `Channel.Paired` calls `c.command(m)` without an error check.
