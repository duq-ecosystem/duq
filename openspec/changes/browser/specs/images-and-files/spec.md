## ADDED Requirements

### Requirement: Multimodal image blobs in tool results without journal bloat
`tools.Result` SHALL carry `Blobs []tools.Blob` (`Name`, `MimeType`, `Data`), round-tripped via `duq.engine.v2.ToolResult.blobs` in `internal/engine/remote` and populated from `*sdk.ImageContent` in `internal/connectors/mcp`. Active steps SHALL emit `*mcp.ImageContent` in `internal/engine/mcpbridge` and a trailing `role: "user"` `image_url` message in `internal/engine/native`, while `events` `ToolResponse` parts keep only `[image: <mime>, <bytes> bytes]` notes.

#### Scenario: Pipeline: MCP client, remote engine, mcpbridge, and native engine deliver tool result image blobs
- **WHEN** an MCP tool or built-in tool returns a `tools.Result` containing text and an `image/jpeg` `tools.Blob` across `connectors/mcp`, `engine/remote`, `engine/mcpbridge`, and `engine/native`
- **THEN** `connectors/mcp` populates `Result.Blobs` with the decoded bytes, `engine/remote` round-trips `ToolResult.blobs`, `mcpbridge` delivers `*mcp.ImageContent` to `claude`/`antigravity` while recording only the compact `[image: image/jpeg, ...]` note in `Taken()` `ToolResponse` parts, and `native` sends the `role: "tool"` text followed by a `role: "user"` `image_url` data URI in the next completion request
