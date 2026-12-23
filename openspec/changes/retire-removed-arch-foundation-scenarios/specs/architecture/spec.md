## REMOVED Requirements

### Requirement: An unexpected frame ends a node's link
**Reason**: The hand-rolled frame stream between core and node was replaced by `grpctunnel` serving `duq.node.v1.NodeService` RPCs; neither core nor node parses custom frames.
**Migration**: None; `grpctunnel` handles framing and unknown RPCs are covered by `internal/nodes/link/link_test.go`.
