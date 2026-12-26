package node

import "github.com/duq-ecosystem/duq/internal/nodes"

// Name is a validated node identifier (delegating validation to internal/nodes).
type Name struct {
	inner nodes.Name
}

// Key is a validated 64-hex-digit node secret (delegating validation and hashing to internal/nodes).
type Key struct {
	inner nodes.Key
}

// ParseName parses and validates a node name using internal/nodes.ParseName.
func ParseName(text string) (Name, error) {
	n, err := nodes.ParseName(text)
	if err != nil {
		return Name{}, err
	}
	return Name{inner: n}, nil
}

// ParseKey parses and validates a node key using internal/nodes.ParseKey.
func ParseKey(text string) (Key, error) {
	k, err := nodes.ParseKey(text)
	if err != nil {
		return Key{}, err
	}
	return Key{inner: k}, nil
}

// FromNodesName wraps an internal nodes.Name for desktop composition roots.
func FromNodesName(n nodes.Name) Name {
	return Name{inner: n}
}

// FromNodesKey wraps an internal nodes.Key for desktop composition roots.
func FromNodesKey(k nodes.Key) Key {
	return Key{inner: k}
}

// NodesName returns the underlying internal nodes.Name.
func (n Name) NodesName() nodes.Name {
	return n.inner
}

// NodesKey returns the underlying internal nodes.Key.
func (k Key) NodesKey() nodes.Key {
	return k.inner
}

// String returns the validated node name string.
func (n Name) String() string {
	return n.inner.String()
}

// UnmarshalText implements encoding.TextUnmarshaler for Name.
func (n *Name) UnmarshalText(text []byte) error {
	parsed, err := ParseName(string(text))
	if err != nil {
		return err
	}
	*n = parsed
	return nil
}

// Text returns the raw 64-hex-digit node key text.
func (k Key) Text() string {
	return k.inner.Text()
}

// UnmarshalText implements encoding.TextUnmarshaler for Key.
func (k *Key) UnmarshalText(text []byte) error {
	parsed, err := ParseKey(string(text))
	if err != nil {
		return err
	}
	*k = parsed
	return nil
}
