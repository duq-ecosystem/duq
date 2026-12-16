package e2e

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
)

// sharedPostgres is the Postgres container of the tests that need a database; it starts with the first of them, and
// each gets a database of its own in it. setUp removes it after the tests.
var (
	sharedPostgres   testcontainers.Container
	postgresEndpoint = sync.OnceValues(startPostgres)
)

// startPostgres starts the shared Postgres container and returns its host and port.
func startPostgres() (string, error) {
	image, err := composeImage("postgres")
	if err != nil {
		return "", err
	}
	ctx := context.Background()
	sharedPostgres, err = testcontainers.Run(ctx, image,
		testcontainers.WithEnv(map[string]string{"POSTGRES_USER": "duq", "POSTGRES_PASSWORD": "duq", "POSTGRES_DB": "duq"}),
		testcontainers.WithExposedPorts("5432/tcp"),
		testcontainers.WithWaitStrategy(
			wait.ForLog("database system is ready to accept connections").WithOccurrence(2),
			wait.ForListeningPort("5432/tcp"),
		),
	)
	if err != nil {
		return "", err
	}
	return sharedPostgres.PortEndpoint(ctx, "5432/tcp", "")
}

// newDatabase creates an empty database of its own for the test and returns its address.
func newDatabase(t *testing.T) string {
	t.Helper()
	endpoint, err := postgresEndpoint()
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	name := make([]byte, 6)
	if _, err := rand.Read(name); err != nil {
		t.Fatal(err)
	}
	database := "test" + hex.EncodeToString(name)
	admin, err := pgx.Connect(ctx, "postgres://duq:duq@"+endpoint+"/duq")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := admin.Close(ctx); err != nil {
			t.Error(err)
		}
	}()
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+database); err != nil {
		t.Fatal(err)
	}
	return "postgres://duq:duq@" + endpoint + "/" + database
}

func TestPairingStatusWithoutAnOwner(t *testing.T) {
	env := withEnv(coreEnv(t), "DUQ_POSTGRES_DSN", ptr(newDatabase(t)))

	stdout, stderr, code := run(t, binary(t, "duq"), env, "pair", "--status")

	if code != 1 || len(stdout) != 0 || stderr != "" {
		t.Fatalf("pair --status exited with %d, stdout %q, stderr %q; want 1 and nothing printed", code, stdout, stderr)
	}
}

func TestPairingByAnIdentifier(t *testing.T) {
	env := withEnv(coreEnv(t), "DUQ_POSTGRES_DSN", ptr(newDatabase(t)))

	stdout, stderr, code := run(t, binary(t, "duq"), env, "pair", "--external-id", "42")

	if code != 0 || !slices.Equal(stdout, []string{"Owner: 42"}) {
		t.Fatalf("pair --external-id 42 exited with %d, stdout %q, stderr %q; want 0 and Owner: 42", code, stdout, stderr)
	}
	if _, stderr, code := run(t, binary(t, "duq"), env, "pair", "--status"); code != 0 {
		t.Fatalf("pair --status after the pairing exited with %d, stderr %q; want 0", code, stderr)
	}
}

func TestPairingStatusReportsAnError(t *testing.T) {
	_, stderr, code := run(t, binary(t, "duq"), coreEnv(t), "pair", "--status")
	if code != 2 {
		t.Errorf("pair --status exited with %d, want 2", code)
	}
	if !strings.HasPrefix(stderr, "duq: DUQ_POSTGRES_DSN: ") || strings.Count(stderr, "\n") != 1 || !strings.HasSuffix(stderr, "\n") {
		t.Errorf("stderr %q is not one line that starts with %q", stderr, "duq: DUQ_POSTGRES_DSN: ")
	}
}
