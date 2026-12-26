# Proposal: node-auto-upgrade

## Problem
After the core (`duq`) deploys a new revision, already-paired `duq-node` daemons reconnect to `:9090`, but remain on their old binary version with `update available` until the owner manually triggers an upgrade.

## Solution
Automatically trigger a signed self-upgrade on tunnel acceptance (`Link.accept`) whenever a connected node reports a `Version` differing from the core's `revision`, bounded against duplicate in-flight calls and repeated failures, with per-iteration Job Object cleanup on Windows.
