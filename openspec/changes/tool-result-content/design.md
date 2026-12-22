## Context

`mcp.Client.Call` calls a tool in a session of the MCP Go SDK and returns `tools.Result`, whose `Content` is one
string. Today a loop of `Call` gives every content of `CallToolResult.Content` to `text`, which returns the text of a
text content and a mark `[<type>]` of any other; `Call` joins the lines by a line break and cuts the whole at
`DUQ_CONNECTORS_RESULT_LIMIT`. `CallToolResult.StructuredContent` is read by nobody.

## What the MCP specification says of a tool's result

The SDK of `go.mod`, `github.com/modelcontextprotocol/go-sdk` v1.9.1, sends the revision `2026-07-28` as the latest
it speaks and takes an older one a server answers with (`mcp/shared.go`, `latestProtocolVersion`,
`supportedProtocolVersions`). The sentences are of the page
<https://modelcontextprotocol.io/specification/2026-07-28/server/tools>, the section "Tool Result"; the page of the
revision before it, <https://modelcontextprotocol.io/specification/2025-11-25/server/tools>, has the same sentences
but the one named.

- The kinds of content: "**Unstructured** content is returned in the `content` field of a result, and can contain
  multiple content items of different types", and the note under it names them all: "All content types (text, image,
  audio, resource links, and embedded resources) support optional annotations". The requirement names each and no other.
- An image and audio are base64 data with a MIME type and nothing else (`"data": "base64-encoded-data"`,
  `"mimeType": "image/png"`): there is no text of them to read.
- A resource link: "A tool **MAY** return links to Resources, to provide additional context or data. In this case,
  the tool will return a URI that can be subscribed to or fetched by the client", and "Resource links returned by
  tools are not guaranteed to appear in the results of a `resources/list` request."
- An embedded resource: "Resources **MAY** be embedded to provide additional context or data using a suitable URI
  scheme."
- What a resource holds, the page <https://modelcontextprotocol.io/specification/2026-07-28/server/resources>, the
  section "Resource Contents": "Resources can contain either text or binary data", the first with `uri`, `mimeType`
  and `text`, the second with `uri`, `mimeType` and `blob` (`"blob": "base64-encoded-data"`). The section "Resource"
  of the same page: "`uri`: Unique identifier for the resource", "`name`: The name of the resource.", and, each
  marked optional, `title`, `description`, `icons`, `mimeType`, `annotations`, `size`.
- Structured content: "**Structured** content is returned as a JSON value in the `structuredContent` field of a
  result. This can be any JSON value (object, array, string, number, boolean, or null) that conforms to the tool's
  `outputSchema` if one is defined." The revision `2025-11-25` says "as a JSON object" and stops there.
- Structured content beside content, both revisions: "For backwards compatibility, a tool that returns structured
  content SHOULD also return the serialized JSON in a TextContent block."

## Structure

No package, port, table, variable or library is added.

| Name | What changes | Decision |
|---|---|---|
| `mcp.read` | New: the one function that returns what the model reads of a `CallToolResult` | D-1 … D-5 |
| `mcp.text` | Deleted; its switch is the body of `read` | D-1 |
| `mcp.Client.Call` | Calls `read`, then cuts the text at the bound, as before | D-1 |

`internal/connectors/mcp` imports nothing new: `encoding/json` and `strings` are imported already. The SDK's types
read are `CallToolResult` (`Content`, `StructuredContent`), `TextContent`, `ImageContent`, `AudioContent`,
`ResourceLink` (`URI`, `Name`), `EmbeddedResource` (`Resource`) and `ResourceContents` (`URI`, `Text`, `Blob`), read
in the module's source, `mcp/content.go` and `mcp/protocol.go`.

## Decisions

- **D-1 One function, one line a content.** `read` returns the text of the requirement
  `The model reads the content of a tool's result` and an error; `Call` cuts what it returns. The bound applies
  after the join, where it is today.

- **D-2 A resource link is `[resource_link] <uri> <name>`.** The owner named the address and the name. The mark
  stays first, as the marks of an image and of audio are, and says what the two words after it are. The address is
  before the name because a URI holds no space and a name may: what follows the second space is the name whole. The
  title, the description, the MIME type and the size are optional in the specification and were not named by the
  owner.

- **D-3 An embedded resource with text is its text; with binary data it is `[resource] <uri>`.** The specification
  gives a resource two forms, text or binary data. The text is what the owner named. Binary data is what an image
  and audio are, base64 with a MIME type, so it is a mark as they are; unlike them a resource always has an address
  ("Unique identifier for the resource"), and the address is what tells the model which resource it was not given,
  as it does for a link. The MIME type is optional and is told of no image and no audio, so it is not told here.
  The SDK decodes `blob` into `ResourceContents.Blob`, which is nil for a resource with text: a resource whose
  `Blob` is not nil is the binary one, the same test the SDK's own `MarshalJSON` makes.

- **D-4 Structured content is read only when the result holds no content.** The specification asks a server that
  returns structured content to return the same JSON as a text as well; a result that follows it would be read
  twice if both were read, so the content alone is read. A result that does not follow it and holds content of
  another meaning beside its structured content is read by its content too: the content is what a server writes
  for the reader, and one rule without a comparison of the two. The JSON is written by `encoding/json` from the
  value the SDK decoded: an `Encoder` with `SetEscapeHTML(false)`, its closing line break removed. It is on one
  line, the members of an object ordered by name; a number is the SDK's `json.Number`, so it is the server's own
  digits; `<`, `>` and `&` are not replaced by `<`, `>` and `&`, which `json.Marshal` does for a
  web page and a model has no use for. Structured content that is the JSON `null` is the text `null`: the SDK
  keeps a present `null` apart from an absent field, and the revision `2026-07-28` allows it.

- **D-5 A resource without its contents is the server's failure.** The SDK decodes `"type": "resource"` without the
  field `resource` into an `EmbeddedResource` whose `Resource` is nil. `read` returns the error
  `a tool's result holds a resource without its contents`, beside the one of a content of another kind; as that
  one, it ends the session's work after the server answered, so `seen.ended` tells it as a failure of the kind
  answered, and the manager as `<title> did not answer: <cause>`. The value is checked where it is read; a nil
  dereference would end the core.

- **D-6 The frame of a result does not change.** A third party's words are quoted in a frame where Duq mixes them
  into a text of its own (`connector-sign-in`, `Every word from outside is quoted in a notice`; `said.framed` of
  the manager). The result of a call is never such a text: `Manager.call` returns the `tools.Result` of the client
  as it is, and the agent records it as the response of that tool call, which is the place of the conversation
  where a model reads what a tool said and nobody else's words. The text of a resource, the address and the name
  of a link and the JSON of structured content are parts of the same one string as the text content beside them,
  so they are bounded, recorded and given to the model by the same path, and no new path exists. A server could
  write the line `[image]` in a text content before this change, and can write a line that looks like a link's
  after it: every line of a result is the server's.

  *Rejected:* quoting the address and the name of a link: a text content on the next line is not quoted, so the
  quotes would frame nothing.

## Risks

- A result that holds a large text resource is now cut at `DUQ_CONNECTORS_RESULT_LIMIT` where it was the nine bytes
  of a mark. The bound is the one of every result.
- A server that returns structured content and a short human summary as its content (the example
  `Found 2 users: …` of the specification) is read by the summary alone. This is the rule of D-4, not a loss this
  change brings: before it, structured content was read never.
