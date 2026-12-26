# Proposal: node-file-transfer

## Why

Chat attachments are bounded by Telegram Bot API limits and Postgres/LLM context constraints, so they cannot move multi-gigabyte files between the owner's machines. At the same time, the default Telegram attachment limit (10 MiB) was below Telegram's actual Bot API ceiling (20 MiB inbound via `getFile`, 50 MiB outbound via `sendDocument`/`sendPhoto`).

## What Changes

- **Streaming node-to-node file transfer**: Add `ReadFile` (server-streaming) and `WriteFile` (client-streaming) RPCs to `duq.node.v1.NodeService`. Files stream in 256 KiB chunks with constant memory usage, HTTP/2 backpressure, end-to-end SHA-256 verification, and atomic temp-file + rename writes on the destination node — with no artificial file size limit.
- **Core relay & built-in `node_transfer` tool**: Add `nodes.FileTransfer` interface implemented by `internal/nodes/link`, and expose the `node_transfer` tool (`Consequences: true`, owner-approved via `A-12`) in `internal/nodes/manager`.
- **Telegram Bot API full limits**: Raise default inbound `DUQ_MEDIA_MAX_BYTES` to 20 MiB (`20971520`), add outbound `DUQ_MEDIA_SEND_MAX_BYTES` defaulting to 50 MiB (`52428800`), and raise internal engine gRPC message size to 64 MiB.

## Capabilities

### New Capabilities

- `node-file-transfer`: Streaming, size-unbounded file transfer between paired `duq-node` devices with SHA-256 verification and owner approval via `node_transfer`.

### Modified Capabilities

- `images-and-files`: Raise default Telegram inbound media limit to 20 MiB and outbound `send_file` limit to 50 MiB.

## Impact

- `proto/duq/node/v1/node.proto`, `internal/gen/duq/node/v1`, `web/src/gen/duq/node/v1`
- `internal/node`, `internal/node/host`, `cmd/duq-node`
- `internal/nodes`, `internal/nodes/link`, `internal/nodes/manager`
- `cmd/duq`, `internal/channel/telegram`, `deploy/.env.example`, `deploy/compose.yaml`
