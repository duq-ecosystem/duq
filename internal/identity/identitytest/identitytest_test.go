package identitytest

import (
	"testing"

	"github.com/duq-ecosystem/duq/internal/identity"
)

func TestTheIdentityInMemoryKeepsTheContract(t *testing.T) {
	t.Parallel()
	Contract(t, func(*testing.T) identity.Identity { return New() })
}
