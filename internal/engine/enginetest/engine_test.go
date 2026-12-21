package enginetest_test

import (
	"testing"

	"github.com/duq-ecosystem/duq/internal/engine/adapter"
	"github.com/duq-ecosystem/duq/internal/engine/enginetest"
)

func TestTheCredentialsInMemoryKeepTheContract(t *testing.T) {
	t.Parallel()
	enginetest.CredentialsContract(t, func(*testing.T) adapter.Credentials { return &enginetest.Credentials{} })
}
