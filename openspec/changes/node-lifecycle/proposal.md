# Proposal: node-lifecycle

## Why

Only the server node (`server`) is installed and upgraded automatically by `duq install`. Remote nodes (Linux PCs, laptops, smart speakers) require manual key generation, manual copying of the `duq-node` binary and wake-word ONNX assets, manual `systemd --user` service setup, and manual rebuilds on every update, with no way for Duq or the Mini App to add, rename, upgrade, or remove nodes.

## What Changes

- Bundle the `openWakeWord` ONNX models in `voice/wake/` into `DUQ_IMAGE` (`Dockerfile`).
- Persist 15-minute single-use node invites (`node_invites` table in `0017_node_invites.sql`, keyed by SHA-256 of the token).
- Serve `/node-install/{token}` (`sh` installer), `/node-install/{token}/duq-node`, `/node-install/{token}/voice-assets.tar.gz`, and `POST /node-install/{token}/claim` on `DUQ_CLIENT_ORIGIN`.
- Extend `duq-node` with `install --user`, `upgrade`, and `uninstall`, plus remote `NodeService.Upgrade` and `NodeUpdateService.DownloadBinary` over the TLS-pinned gRPC connection.
- Extend `link.Link` with `Upgrade` and `Disconnect` (closing both reverse tunnels and active `NodeVoiceService.Stream` sessions on revoke/removal).
- Add `internal/nodes/manager` with lifecycle operations and built-in tools (`nodes_list`, `nodes_invite`, `nodes_rename`, `nodes_upgrade`, `nodes_remove`).
- Extend `ClientService` and the Mini App `Nodes` UI (`+ Add`, rename, upgrade, reinstall command, remove).
- Add `duq node --invite` and `duq node --remove` CLI modes.

## What Is Stored

- `node_invites` (`token_hash`, `name`, `title`, `expires_at`, `created_at`) in Postgres.

## What Is Deliberately Absent

- Third-party relay servers, public unauthenticated binary endpoints, or removing/overwriting the server's own local node.
