// Package integration holds the tests that need a system outside the test's process: one Postgres and one NATS,
// started once for the whole run, and the programs and the operating system a unit test cannot show. Under -short it
// starts nothing and runs no test.
package integration

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nats-io/nats.go"
	natsjs "github.com/nats-io/nats.go/jetstream"
	"github.com/testcontainers/testcontainers-go"
	tcnats "github.com/testcontainers/testcontainers-go/modules/nats"
	"github.com/testcontainers/testcontainers-go/wait"

	"github.com/duq-ecosystem/duq/internal/migrations"
)

var (
	// repoRoot is the root of the repository.
	repoRoot string
	// postgresEndpoint is the host and port of the Postgres of the run.
	postgresEndpoint string
	// natsImage is the image of NATS the stack uses, and natsURL the address of the NATS of the run.
	natsImage, natsURL string
)

// discard is the log of the adapters of these tests.
var discard = slog.New(slog.NewTextHandler(io.Discard, nil))

func TestMain(m *testing.M) {
	flag.Parse()
	if testing.Short() {
		os.Exit(0)
	}
	code, err := setUp(m)
	if err != nil {
		fmt.Fprintln(os.Stderr, "integration:", err)
		os.Exit(1)
	}
	os.Exit(code)
}

// setUp starts the Postgres and the NATS of the run, runs the tests and removes them.
func setUp(m *testing.M) (int, error) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		return 0, err
	}
	repoRoot = root
	defer removeBuilds()
	postgresImage, err := composeImage("postgres")
	if err != nil {
		return 0, err
	}
	natsImage, err = composeImage("nats")
	if err != nil {
		return 0, err
	}
	ctx := context.Background()
	database, err := testcontainers.Run(ctx, postgresImage,
		testcontainers.WithEnv(map[string]string{"POSTGRES_USER": "duq", "POSTGRES_PASSWORD": "duq", "POSTGRES_DB": "duq"}),
		testcontainers.WithExposedPorts("5432/tcp"),
		testcontainers.WithWaitStrategy(
			wait.ForLog("database system is ready to accept connections").WithOccurrence(2),
			wait.ForListeningPort("5432/tcp"),
		),
	)
	defer terminate(database)
	if err != nil {
		return 0, err
	}
	postgresEndpoint, err = database.PortEndpoint(ctx, "5432/tcp", "")
	if err != nil {
		return 0, err
	}
	bus, err := tcnats.Run(ctx, natsImage)
	defer terminate(bus)
	if err != nil {
		return 0, err
	}
	natsURL, err = bus.ConnectionString(ctx)
	if err != nil {
		return 0, err
	}
	return m.Run(), nil
}

// terminate removes a container of the run, when it was started.
func terminate(c testcontainers.Container) {
	if err := testcontainers.TerminateContainer(c); err != nil {
		fmt.Fprintln(os.Stderr, "integration: terminate container:", err)
	}
}

// composeImage reads the image of the service from compose.yaml, its single source.
func composeImage(service string) (string, error) {
	cmd := exec.Command("docker", "compose", "--env-file", ".env.example", "config", "--format", "json")
	cmd.Dir = filepath.Join(repoRoot, "deploy")
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("docker compose config: %w", err)
	}
	var config struct {
		Services map[string]struct {
			Image string `json:"image"`
		} `json:"services"`
	}
	if err := json.Unmarshal(out, &config); err != nil {
		return "", err
	}
	image := config.Services[service].Image
	if image == "" {
		return "", errors.New("compose.yaml has no image of " + service)
	}
	return image, nil
}

// newDatabase creates an empty database of its own for the test in the Postgres of the run and returns its address.
func newDatabase(t *testing.T) string {
	t.Helper()
	name := make([]byte, 6)
	if _, err := rand.Read(name); err != nil {
		t.Fatal(err)
	}
	database := "test" + hex.EncodeToString(name)
	admin, err := pgx.Connect(t.Context(), "postgres://duq:duq@"+postgresEndpoint+"/duq")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := admin.Close(context.Background()); err != nil {
			t.Error(err)
		}
	}()
	if _, err := admin.Exec(t.Context(), "CREATE DATABASE "+database); err != nil {
		t.Fatal(err)
	}
	return "postgres://duq:duq@" + postgresEndpoint + "/" + database
}

// newPool returns a pool of an empty database of its own for the test.
func newPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool, err := pgxpool.New(t.Context(), newDatabase(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

// migratedPool returns a pool of a database of its own for the test with the migrations applied.
func migratedPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool := newPool(t)
	if err := migrations.Up(t.Context(), pool); err != nil {
		t.Fatal(err)
	}
	return pool
}

// connectBus connects a client of the test to the NATS of the run.
func connectBus(t *testing.T) *nats.Conn {
	t.Helper()
	nc, err := nats.Connect(natsURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(nc.Close)
	return nc
}

// newJetStream returns the JetStream of the NATS of the run.
func newJetStream(t *testing.T) natsjs.JetStream {
	t.Helper()
	js, err := natsjs.New(connectBus(t))
	if err != nil {
		t.Fatal(err)
	}
	return js
}

// uniqueName returns a name no other test of the run has: prefix and hexadecimal digits.
func uniqueName(t *testing.T, prefix string) string {
	t.Helper()
	b := make([]byte, 6)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	return prefix + hex.EncodeToString(b)
}
