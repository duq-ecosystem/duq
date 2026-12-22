// Package tunnel is the metadata a node opens its tunnel to the core with, written once for the core's side of the
// tunnel and for the node.
package tunnel

// NameHeader is the metadata key of the name a node opens its tunnel with.
const NameHeader = "duq-node-name"

// KeyHeader is the metadata key of the key a node opens its tunnel with, given after KeyScheme.
const KeyHeader = "authorization"

// KeyScheme is the prefix of a node's key in KeyHeader.
const KeyScheme = "Bearer "
