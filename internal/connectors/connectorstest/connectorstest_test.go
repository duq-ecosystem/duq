package connectorstest

import (
	"testing"

	"github.com/duq-ecosystem/duq/internal/connectors"
)

func TestTheStoreInMemoryKeepsTheContract(t *testing.T) {
	t.Parallel()
	Contract(t, func(*testing.T) connectors.Store { return New() })
}
