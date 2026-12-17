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
	"github.com/nats-io/nats.go"
	natsjs "github.com/nats-io/nats.go/jetstream"
	"github.com/testcontainers/testcontainers-go"
	tcnats "github.com/testcontainers/testcontainers-go/modules/nats"
	"github.com/testcontainers/testcontainers-go/wait"

	"github.com/duq-ecosystem/duq/internal/channel"
	"github.com/duq-ecosystem/duq/internal/channel/telegram"
	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/identity"
	identitypg "github.com/duq-ecosystem/duq/internal/identity/postgres"
	"github.com/duq-ecosystem/duq/internal/inbox/jetstream"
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

// composeImage reads the image of the service from compose.yaml, its single source.
func composeImage(service string) (string, error) {
	cmd := exec.Command("docker", "compose", "--env-file", ".env.example", "config", "--format", "json")
	cmd.Dir = filepath.Join("..", "..", "deploy")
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
	return config.Services[service].Image, nil
}

// newDatabase creates a database of its own for the test in the package's Postgres, migrates it and returns a pool
// of it.
func newDatabase(t *testing.T) *pgxpool.Pool {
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

func TestTheMigrationsLeaveNoSignInQuestions(t *testing.T) {
	pool := newDatabase(t)
	var table *string
	if err := pool.QueryRow(context.Background(), "SELECT to_regclass('sign_in_questions')::text").Scan(&table); err != nil {
		t.Fatal(err)
	}
	if table != nil {
		t.Fatalf("the database holds the table %s, want none", *table)
	}
}

// owner is the Telegram identifier and chat of the owner in these tests.
const owner = "4242"

// withOwner returns the identity of the database of pool with the owner paired in Telegram.
func withOwner(t *testing.T, pool *pgxpool.Pool) *identitypg.Identity {
	t.Helper()
	ids := identitypg.New(pool)
	if _, err := ids.PairOwner(context.Background(), identity.Account{Channel: "telegram", ExternalID: owner, Address: owner}); err != nil {
		t.Fatal(err)
	}
	return ids
}

// newInbox starts a NATS server of its own for the test and returns the opened inbox on it and its stream.
func newInbox(t *testing.T) (*jetstream.Inbox, natsjs.Stream) {
	t.Helper()
	image, err := composeImage("nats")
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	server, err := tcnats.Run(ctx, image)
	t.Cleanup(func() {
		if err := testcontainers.TerminateContainer(server); err != nil {
			t.Error(err)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	url, err := server.ConnectionString(ctx)
	if err != nil {
		t.Fatal(err)
	}
	nc, err := nats.Connect(url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(nc.Close)
	js, err := natsjs.New(nc)
	if err != nil {
		t.Fatal(err)
	}
	in := jetstream.New(js, discard)
	if err := in.Open(ctx); err != nil {
		t.Fatal(err)
	}
	stream, err := js.Stream(ctx, "DUQ_INBOX")
	if err != nil {
		t.Fatal(err)
	}
	return in, stream
}

// stored returns the number of inputs the stream holds.
func stored(t *testing.T, stream natsjs.Stream) uint64 {
	t.Helper()
	info, err := stream.Info(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return info.State.Msgs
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
		PollTimeout: 50,
	}, discard)
	if err != nil {
		t.Fatal(err)
	}
	return ch
}

// current is the version of the agents of these tests that do not look at the greeting of a version.
var current = Version{Name: "1.2.3.4", Notes: func(string) ([]Note, error) {
	return []Note{{Version: "1.2.3.4", Text: "Reads voice messages."}}, nil
}}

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

func TestCoreWithoutAnOwnerDoesNotStart(t *testing.T) {
	pool := newDatabase(t)
	j := postgres.New(pool)
	ch := unreachable(t)
	a := New(discard, nil, j, nil, identitypg.New(pool), Limits{Tokens: 1}, current, ch.Name(), ch)

	err := a.Start(context.Background())
	if err == nil || err.Error() != "no owner is paired; run the install command on the server" {
		t.Fatalf("Start returned %v, want the error that no owner is paired", err)
	}
	if got := types(t, j); len(got) != 0 {
		t.Fatalf("the journal holds %v, want nothing", got)
	}
}

func TestUndeliveredAnswerStopsTheCore(t *testing.T) {
	pool := newDatabase(t)
	j := postgres.New(pool)
	ch := unreachable(t)
	input := mustEvent(t, 0, inputReceived, inputData{
		Channel: ch.Name(),
		Address: owner,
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
	a := New(discard, nil, j, nil, withOwner(t, pool), Limits{Tokens: 100}, current, ch.Name(), ch)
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

func TestASilentAnswerNeedsNoChannel(t *testing.T) {
	pool := newDatabase(t)
	j := postgres.New(pool)
	ch := unreachable(t)
	input := mustEvent(t, 0, inputReceived, inputData{
		Channel: ch.Name(),
		Address: owner,
		Message: dialog.Message{Role: dialog.User, Parts: []dialog.Part{{Type: dialog.Text, Content: "one"}}},
	})
	input.Origin = "telegram:1"
	seq := appendEvent(t, j, input)
	appendEvent(t, j, mustEvent(t, seq, turnStarted, struct{}{}))
	appendEvent(t, j, mustEvent(t, seq, modelReplied, repliedData{
		Message: dialog.Message{Role: dialog.Assistant, Parts: []dialog.Part{{Type: dialog.Text, Content: silence}}},
		Usage:   dialog.Usage{InputTokens: 1, OutputTokens: 1},
	}))
	appendEvent(t, j, mustEvent(t, seq, turnFinished, finishedData{}))
	a := New(discard, nil, j, nil, withOwner(t, pool), Limits{Tokens: 100}, current, ch.Name(), ch)
	ctx := context.Background()
	if err := a.Start(ctx); err != nil {
		t.Fatal(err)
	}

	if err := a.advance(ctx); err != nil {
		t.Fatalf("advance returned %v, want nothing sent and no error", err)
	}
	events, err := j.Read(ctx, 0)
	if err != nil {
		t.Fatal(err)
	}
	last := events[len(events)-1]
	if last.Type != answerWithheld || last.Turn != seq || string(last.Data) != "{}" {
		t.Fatalf("the journal ends with %s of turn %d holding %s, want %s of turn %d holding {}", last.Type, last.Turn, last.Data, answerWithheld, seq)
	}
}

func TestMessageOfAStrangerIsNotKept(t *testing.T) {
	pool := newDatabase(t)
	j := postgres.New(pool)
	in, stream := newInbox(t)
	ch := unreachable(t)
	a := New(discard, nil, j, in, withOwner(t, pool), Limits{Tokens: 100}, current, ch.Name(), ch)

	err := a.accept(context.Background(), ch, channel.Inbound{ID: "7", Sender: "41", Address: "41", Text: "hello"})

	if err == nil || !strings.Contains(err.Error(), "send the stranger's reply") || !strings.Contains(err.Error(), "sendRichMessage") {
		t.Fatalf("accept returned %v, want the error of sending the stranger's reply", err)
	}
	if n := stored(t, stream); n != 0 {
		t.Fatalf("the inbox holds %d inputs, want none", n)
	}
	if got := types(t, j); len(got) != 0 {
		t.Fatalf("the journal holds %v, want nothing", got)
	}
}

func TestABareStartOfTheOwnerStartsNoTurn(t *testing.T) {
	pool := newDatabase(t)
	j := postgres.New(pool)
	in, stream := newInbox(t)
	ch := unreachable(t)
	a := New(discard, nil, j, in, withOwner(t, pool), Limits{Tokens: 100}, current, ch.Name(), ch)

	err := a.accept(context.Background(), ch, channel.Inbound{ID: "7", Sender: owner, Address: owner, Text: "/start", Command: channel.Start})

	if err != nil {
		t.Fatalf("accept returned %v, want the start signal confirmed with nothing sent", err)
	}
	if n := stored(t, stream); n != 0 {
		t.Fatalf("the inbox holds %d inputs, want none", n)
	}
	if got := types(t, j); len(got) != 0 {
		t.Fatalf("the journal holds %v, want nothing", got)
	}
}

func TestAStartOfAStrangerGetsTheStrangersReply(t *testing.T) {
	pool := newDatabase(t)
	j := postgres.New(pool)
	in, stream := newInbox(t)
	ch := unreachable(t)
	a := New(discard, nil, j, in, withOwner(t, pool), Limits{Tokens: 100}, current, ch.Name(), ch)

	err := a.accept(context.Background(), ch, channel.Inbound{ID: "7", Sender: "41", Address: "41", Text: "/start", Command: channel.Start})

	if err == nil || !strings.Contains(err.Error(), "send the stranger's reply") {
		t.Fatalf("accept returned %v, want the error of sending the stranger's reply", err)
	}
	if n := stored(t, stream); n != 0 {
		t.Fatalf("the inbox holds %d inputs, want none", n)
	}
	if got := types(t, j); len(got) != 0 {
		t.Fatalf("the journal holds %v, want nothing", got)
	}
}

func TestAnUndeclaredCommandOfTheOwnerEntersTheInbox(t *testing.T) {
	pool := newDatabase(t)
	j := postgres.New(pool)
	in, stream := newInbox(t)
	ch := unreachable(t)
	a := New(discard, nil, j, in, withOwner(t, pool), Limits{Tokens: 100}, current, ch.Name(), ch)

	if err := a.accept(context.Background(), ch, channel.Inbound{ID: "7", Sender: owner, Address: owner, Text: "/help"}); err != nil {
		t.Fatal(err)
	}
	if n := stored(t, stream); n != 1 {
		t.Fatalf("the inbox holds %d inputs, want the command", n)
	}
}

func TestTheInputOfTheOwnerNamesTheOwner(t *testing.T) {
	pool := newDatabase(t)
	j := postgres.New(pool)
	in, _ := newInbox(t)
	ch := unreachable(t)
	ids := withOwner(t, pool)
	user, _, _, err := ids.Owner(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	a := New(discard, nil, j, in, ids, Limits{Tokens: 100}, current, ch.Name(), ch)
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	consumed := make(chan error, 1)
	go func() { consumed <- a.consume(ctx) }()

	if err := a.accept(ctx, ch, channel.Inbound{ID: "7", Sender: owner, Address: owner, Text: "hello"}); err != nil {
		t.Fatal(err)
	}
	select {
	case <-a.wake:
	case err := <-consumed:
		t.Fatalf("consume ended with %v before the input reached the journal", err)
	}
	stop()
	if err := <-consumed; err != nil {
		t.Fatal(err)
	}

	events, err := j.Read(context.Background(), 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 1 || events[0].Type != inputReceived || events[0].Origin != "telegram:7" {
		t.Fatalf("the journal holds %+v, want one input.received of telegram:7", events)
	}
	var data struct {
		User string `json:"user"`
	}
	if err := json.Unmarshal(events[0].Data, &data); err != nil {
		t.Fatal(err)
	}
	if data.User != user.ID {
		t.Fatalf("the input.received names the user %q, want the owner %q", data.User, user.ID)
	}
}
