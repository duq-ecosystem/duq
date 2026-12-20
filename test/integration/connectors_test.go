package integration

import (
	"testing"

	"github.com/duq-ecosystem/duq/internal/connectors"
	"github.com/duq-ecosystem/duq/internal/connectors/connectorstest"
	connectorspg "github.com/duq-ecosystem/duq/internal/connectors/postgres"
)

func TestTheConnectorsInPostgresKeepTheContract(t *testing.T) {
	t.Parallel()
	connectorstest.Contract(t, func(t *testing.T) connectors.Store {
		t.Helper()
		return connectorspg.New(migratedPool(t))
	})
}
