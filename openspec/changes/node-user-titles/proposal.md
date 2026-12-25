# Proposal: node-user-titles

## Why

Paired nodes are identified internally by a slug (`name`, e.g. `laptop`, `living-pc`), which is hard for the owner to read when multiple devices are paired (`node/phone`, `node/windows`). Each node needs an optional human-readable display name (`title`, e.g. `"ПК в гостиной"`, `"Умная колонка в ванной"`, `"Ноутбук"`) set when adding or connecting the node and shown in the Mini App `Home`, `Nodes`, and `Channels` views.

## What Changes

- Add `title text NOT NULL DEFAULT ''` to `nodes` (`0015_nodes_title.sql`).
- Add `--title` to `duq node` to set `nodes.title` at pairing time, and `DUQ_NODE_TITLE` to `duq-node` (sent in `NodeService.InfoResponse.title` on connect, preserving any existing `nodes.title` when empty).
- Include `title` in `ClientService.GetStatus` `NodeStatus`, expand voice-capable nodes in `Channels` by `title` (or `name` if untitled) without the `node/` prefix, and render `title` as the primary label in the Mini App.
- Keep one stateful `OpusFrameDecoder` per `BareVoiceSession` in `duq-voice` instead of recreating a C decoder on every 20 ms frame.

## What Is Stored

- `nodes.title` (`text NOT NULL DEFAULT ''`) in Postgres.

## What Is Deliberately Absent

- Changing or relaxing the immutable technical `nodes.name` slug used for authentication, gRPC routing, and `secrets.Node(name)`.
