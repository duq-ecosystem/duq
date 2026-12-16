package agent

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"

	"github.com/duq-ecosystem/duq/internal/channel/telegram"
	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/journal"
	"github.com/duq-ecosystem/duq/internal/journal/postgres"
	"github.com/duq-ecosystem/duq/internal/migrations"
)

// discard is the log of the agents of these tests.
var discard = slog.New(slog.NewTextHandler(io.Discard, nil))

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
			fmt.Fprintln(os.Stderr, "agent: terminate container:", err)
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
	cmd.Dir = filepath.Join("..", "..")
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

// newJournal creates a database of its own for the test in the package's Postgres, migrates it and returns the
// journal in it.
func newJournal(t *testing.T) *postgres.Journal {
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
	return postgres.New(pool)
}

// unreachable returns a Telegram channel whose Bot API address is a port nothing listens on, so that every send
// fails.
func unreachable(t *testing.T) *telegram.Channel {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	ch, err := telegram.New(telegram.Config{
		Token:       "1:" + strings.Repeat("a", 35), // the form of a bot token, of no bot
		APIURL:      "http://" + addr,
		Owner:       4242,
		PollTimeout: 50,
	}, discard)
	if err != nil {
		t.Fatal(err)
	}
	return ch
}

// appendEvent appends one event and returns its seq.
func appendEvent(t *testing.T, j journal.Journal, e journal.Event) int64 {
	t.Helper()
	ctx := context.Background()
	if err := j.Append(ctx, e); err != nil {
		t.Fatal(err)
	}
	events, err := j.Read(ctx, 0)
	if err != nil {
		t.Fatal(err)
	}
	return events[len(events)-1].Seq
}

// mustEvent returns the event of the turn with the data.
func mustEvent(t *testing.T, turn int64, eventType string, data any) journal.Event {
	t.Helper()
	e, err := event(turn, eventType, data)
	if err != nil {
		t.Fatal(err)
	}
	return e
}

// types returns the types of the events of the journal, in order.
func types(t *testing.T, j journal.Journal) []string {
	t.Helper()
	events, err := j.Read(context.Background(), 0)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range events {
		out = append(out, e.Type)
	}
	return out
}

func TestUndeliveredGreetingStopsTheStart(t *testing.T) {
	j := newJournal(t)
	a := New(discard, nil, j, nil, Limits{Tokens: 1}, unreachable(t))

	if err := a.Start(context.Background()); err == nil {
		t.Fatal("Start returned nil although the greeting could not be sent")
	}
	if got := types(t, j); len(got) != 0 {
		t.Fatalf("the journal holds %v, want nothing", got)
	}
}

func TestUndeliveredAnswerStopsTheCore(t *testing.T) {
	j := newJournal(t)
	ch := unreachable(t)
	appendEvent(t, j, mustEvent(t, 0, ownerGreeted, greetedData{Channel: ch.Name()}))
	input := mustEvent(t, 0, inputReceived, inputData{
		Channel: ch.Name(),
		Address: ch.Owner(),
		Message: dialog.Message{Role: dialog.User, Parts: []dialog.Part{{Type: dialog.Text, Content: "one"}}},
	})
	input.Origin = "telegram:1"
	seq := appendEvent(t, j, input)
	appendEvent(t, j, mustEvent(t, seq, turnStarted, struct{}{}))
	appendEvent(t, j, mustEvent(t, seq, modelReplied, repliedData{
		Message: dialog.Message{Role: dialog.Assistant, Parts: []dialog.Part{{Type: dialog.Text, Content: "answer"}}},
		Usage:   dialog.Usage{InputTokens: 1, OutputTokens: 1},
	}))
	appendEvent(t, j, mustEvent(t, seq, turnFinished, finishedData{}))
	a := New(discard, nil, j, nil, Limits{Tokens: 100}, ch)
	ctx := context.Background()
	if err := a.Start(ctx); err != nil {
		t.Fatal(err)
	}

	if err := a.advance(ctx); err == nil {
		t.Fatal("advance returned nil although the answer could not be sent")
	}
	if got := types(t, j); got[len(got)-1] != turnFinished {
		t.Fatalf("the journal holds %v, want it to end with %s", got, turnFinished)
	}
}
