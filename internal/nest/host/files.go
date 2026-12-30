package host

import (
	"github.com/duq-ecosystem/duq/pkg/node"
	"github.com/duq-ecosystem/duq/pkg/node/local"
)

// NewFiles returns a streaming host FileStore for duq nest reusing pkg/node/local.
func NewFiles() node.FileStore {
	return local.NewFiles("")
}

// NewDirLister returns a host DirLister for duq nest reusing pkg/node/local.
func NewDirLister() node.DirLister {
	return local.NewActions("")
}
