// Package integration holds the tests that need a system outside the test's process: one Postgres, started once
// for the whole run, and the programs and the operating system a unit test cannot show. Under -short it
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
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"

	"github.com/duq-ecosystem/duq/internal/migrations"
)

var (
	// repoRoot is the root of the repository.
	repoRoot string
	// postgresEndpoint is the host and port of the Postgres of the run.
	postgresEndpoint string
)

func TestMain(m *testing.M) {
	flag.Parse()
	if testing.Short() {
		os.Exit(0)
	}
	// The test library reads its configuration once, at its first call: the run starts no reaper container, whose
	// image the repository does not pin, and setUp removes the one container it starts.
	if err := os.Setenv("TESTCONTAINERS_RYUK_DISABLED", "true"); err != nil {
		fmt.Fprintln(os.Stderr, "integration:", err)
		os.Exit(1)
	}
	code, err := setUp(m)
	if err != nil {
		fmt.Fprintln(os.Stderr, "integration:", err)
		os.Exit(1)
	}
	os.Exit(code)
}

// Pipeline: A run of the integration tests leaves no container.
// setUp starts the Postgres of the run, runs the tests and removes it.
func setUp(m *testing.M) (int, error) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		return 0, err
	}
	repoRoot = root
	warmIntegration()
	defer removeEngineInstalls()
	defer removeBuilds()
	ctx := context.Background()
	postgresImage, err := composeImage(ctx, "postgres")
	if err != nil {
		return 0, err
	}
	database, err := testcontainers.Run(ctx, postgresImage,
		testcontainers.WithEnv(map[string]string{"POSTGRES_USER": "duq", "POSTGRES_PASSWORD": "duq", "POSTGRES_DB": "duq"}),
		testcontainers.WithCmd("postgres", "-c", "fsync=off", "-c", "synchronous_commit=off", "-c", "full_page_writes=off"),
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
	return m.Run(), nil
}

// terminate removes a container of the run, when it was started.
func terminate(c testcontainers.Container) {
	if err := testcontainers.TerminateContainer(c, testcontainers.StopTimeout(0)); err != nil {
		fmt.Fprintln(os.Stderr, "integration: terminate container:", err)
	}
}

// composeImage reads the image of the service from compose.yaml, its single source.
func composeImage(ctx context.Context, service string) (string, error) {
	cmd := exec.CommandContext(ctx, "docker", "compose", "--env-file", ".env.example", "config", "--format", "json")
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
	if err := migrations.Up(t.Context(), pool, sealer(t).Reseal); err != nil {
		t.Fatal(err)
	}
	return pool
}
