## Why

What the model is given of a tool's result was specified for a text content only. The client of the MCP servers
follows that: of a resource link it gives the mark `[resource_link]` and drops its address and its name, of an
embedded resource it gives the mark `[resource]` and drops its text, and a result that holds structured content and
no content is the empty text. A tool that answers with what it found as a resource, a link or structured data is, to
the model, a tool that answered nothing.

The owner's decision: the model reads the content of a tool's result — the text of an embedded resource, the address
and the name of a resource link, the JSON of structured content when the result has no content; an image and audio
stay the marks `[image]` and `[audio]`.

## What Changes

- One requirement states what the model reads of every kind of content the MCP specification lets a tool's result
  hold, and of structured content.
- **BREAKING** (what the model observes): a resource link is the line `[resource_link] <uri> <name>`; an embedded
  resource with text is its text; an embedded resource with binary data is the line `[resource] <uri>`; a result
  with structured content and no content is the JSON of the structured content. Before: `[resource_link]`,
  `[resource]`, `[resource]`, the empty text.
- An embedded resource that holds no resource is the server's failure, as a content of sampling is. Before, no code
  read the resource.
- One function of `internal/connectors/mcp`, `read`, is that requirement; `text` and the loop of `Client.Call`
  become it.
- The bound of a result (`connector-hardening`) is stated of this text whole. It does not move: it applies after
  the join, as before.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `external-connectors`: what the model reads of a tool's result.
- `connector-hardening`: the bound of a result is the bound of that text.

## Requirements of open changes this change builds on

None. No open change modifies `What a server sends is bounded` or adds a requirement of the new name.

## Impact

Code: `internal/connectors/mcp/client.go` (`read`, called by `Client.Call`; `text` goes).

Stored: nothing.

Dependencies: none added, none removed.

Deliberately absent:

- No request for a resource a link names (`resources/read`), and no fetch of an `https` address: the model is given
  the address and the name, not what is behind them.
- Nothing of an image, of audio or of binary data but its mark: no data, no MIME type, no size.
- Nothing of a resource link but its address and its name: no title, description, MIME type or size. Nothing of an
  embedded resource with text but its text. No annotation of any content.
- No validation of structured content against the tool's output schema, and no reading of structured content beside
  content.
- No bound of its own for any kind of content: the one bound of a result applies to the whole text.
- No frame added to a result or taken from it (the design, D-6).
- The one bounded reader of a body from outside is not in this change: it replaces the readers of three packages
  and the text of a scenario of `connector-hardening`, which is a change of its own. The bound of the tools a server
  lists waits for the owner's decision.
- No scenario of the production installation: which connected server answers with a resource, a link or structured
  content alone was never recorded, and a scenario names no real server. Every scenario is a pipeline one.
