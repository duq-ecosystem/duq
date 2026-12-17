package postgres

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"

	"github.com/duq-ecosystem/duq/internal/migrations"
)

// sharedPostgres is the Postgres container the tests of this package share; it starts with the first test that needs
// it, and each test gets a database of its own in it.
var (
	sharedPostgres   testcontainers.Container
	postgresEndpoint = sync.OnceValues(startPostgres)
)

// TestMain removes the shared Postgres container after the tests; the test wrapper exits with the result of m.Run.
func TestMain(m *testing.M) {
	m.Run()
	if sharedPostgres != nil {
		if err := testcontainers.TerminateContainer(sharedPostgres); err != nil {
			fmt.Fprintln(os.Stderr, "questions: terminate container:", err)
		}
	}
}

// startPostgres starts the shared Postgres container and returns its host and port.
func startPostgres() (string, error) {
	image, err := postgresImage()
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

// postgresImage reads the Postgres image from compose.yaml, its single source.
func postgresImage() (string, error) {
	cmd := exec.Command("docker", "compose", "--env-file", ".env.example", "config", "--format", "json")
	cmd.Dir = filepath.Join("..", "..", "..", "deploy")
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
	return config.Services["postgres"].Image, nil
}

// newPool creates a database of its own for the test in the package's Postgres, migrates it and returns a pool of it.
func newPool(t *testing.T) *pgxpool.Pool {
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
	pool, err := pgxpool.New(ctx, "postgres://duq:duq@"+endpoint+"/"+database)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := migrations.Up(ctx, pool); err != nil {
		t.Fatal(err)
	}
	return pool
}

func covers(t *testing.T, q *Questions, at time.Time) bool {
	t.Helper()
	covered, err := q.Covers(context.Background(), at.Truncate(time.Second))
	if err != nil {
		t.Fatal(err)
	}
	return covered
}

func TestAQuestionCoversTheMessagesSentWhileItWaits(t *testing.T) {
	ctx := context.Background()
	q := New(newPool(t))
	first, err := q.Open(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := q.Answer(ctx, first.ID); err != nil {
		t.Fatal(err)
	}
	if covers(t, q, first.Asked.Add(-time.Second)) {
		t.Error("a message sent before the first question is covered")
	}
	if !covers(t, q, first.Asked) {
		t.Error("a message sent while the first question waited is not covered")
	}
	if covers(t, q, first.Asked.Add(time.Hour)) {
		t.Error("a message sent after the answered question, with none waiting, is covered")
	}
	second, err := q.Open(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !covers(t, q, second.Asked.Add(time.Hour)) {
		t.Error("a message sent while the second question waits is not covered")
	}
	if err := q.CloseOpen(ctx); err != nil {
		t.Fatal(err)
	}
	if covers(t, q, second.Asked.Add(time.Hour)) {
		t.Error("a message sent after the open questions were closed is covered")
	}
	if !covers(t, q, second.Asked) {
		t.Error("a message sent before the open questions were closed is no longer covered")
	}
}
