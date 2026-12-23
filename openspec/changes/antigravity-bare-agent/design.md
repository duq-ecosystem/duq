## Structure

No package, port, table, variable or library is added. The constant `agentFile` of
`internal/engine/antigravity/antigravity.go` gains one line of frontmatter.

## Decisions

- **D-1 The vendor's own property removes the vendor's text.** The documentation of custom agents
  (https://antigravity.google/docs/subagents, read 23.12.2026) says of `excludeDefaultComponents: true`, whose
  default is `false`, that it omits the standard sections of the system prompt and the default tools, so that the
  Markdown body and the explicit `tools` apply. It does not list the sections one by one.
- **D-2 What stays.** Duq's tools do not come from the default components: they come from the server the session
  request names, inherited by `inheritMcp`. Seen on the CLI 1.6.3 through the adapter with the property: the system
  text is obeyed, a tool of Duq is called, a session goes on in the same process and after a new start of it.
