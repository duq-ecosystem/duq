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
	"slices"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"

	"github.com/duq-ecosystem/duq/internal/identity"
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
			fmt.Fprintln(os.Stderr, "identity: terminate container:", err)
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

// pair pairs the owner with the account and returns the owner.
func pair(t *testing.T, ids *Identity, account identity.Account) identity.User {
	t.Helper()
	owner, err := ids.PairOwner(context.Background(), account)
	if err != nil {
		t.Fatal(err)
	}
	return owner
}

// owner returns the owner and its accounts, failing the test when there is none.
func owner(t *testing.T, ids *Identity) (identity.User, []identity.Account) {
	t.Helper()
	user, accounts, ok, err := ids.Owner(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Fatal("there is no owner")
	}
	return user, accounts
}

// resolve returns the user of the account, and whether there is one.
func resolve(t *testing.T, ids *Identity, channel, externalID string) (identity.User, bool) {
	t.Helper()
	user, ok, err := ids.Resolve(context.Background(), channel, externalID)
	if err != nil {
		t.Fatal(err)
	}
	return user, ok
}

func TestTheFirstPairingCreatesTheOwner(t *testing.T) {
	ids := New(newPool(t))
	if _, _, ok, err := ids.Owner(context.Background()); err != nil || ok {
		t.Fatalf("Owner of an empty database returned ok %v and %v, want no owner", ok, err)
	}
	account := identity.Account{Channel: "telegram", ExternalID: "42", Address: "42"}

	paired := pair(t, ids, account)

	user, accounts := owner(t, ids)
	if !paired.Owner || user != paired || paired.ID == "" {
		t.Fatalf("PairOwner returned %+v and Owner %+v, want the same owner", paired, user)
	}
	if !slices.Equal(accounts, []identity.Account{account}) {
		t.Fatalf("the owner's accounts are %+v, want %+v", accounts, account)
	}
	if got, ok := resolve(t, ids, "telegram", "42"); !ok || got != user {
		t.Fatalf("telegram 42 resolves to %+v (%v), want the owner %+v", got, ok, user)
	}
}

func TestPairingAgainInAChannelReplacesTheOwnersAccount(t *testing.T) {
	ids := New(newPool(t))
	first := pair(t, ids, identity.Account{Channel: "telegram", ExternalID: "42", Address: "42"})

	again := pair(t, ids, identity.Account{Channel: "telegram", ExternalID: "43", Address: "43"})

	if again != first {
		t.Fatalf("pairing again returned %+v, want the owner %+v", again, first)
	}
	if got, ok := resolve(t, ids, "telegram", "43"); !ok || got != first {
		t.Fatalf("telegram 43 resolves to %+v (%v), want the owner", got, ok)
	}
	if got, ok := resolve(t, ids, "telegram", "42"); ok {
		t.Fatalf("telegram 42 resolves to %+v, want nobody", got)
	}
	if _, accounts := owner(t, ids); len(accounts) != 1 {
		t.Fatalf("the owner has the accounts %+v, want one", accounts)
	}
}

func TestPairingTheSameAccountAgainKeepsOneAccount(t *testing.T) {
	ids := New(newPool(t))
	first := pair(t, ids, identity.Account{Channel: "telegram", ExternalID: "42", Address: "42"})

	again := pair(t, ids, identity.Account{Channel: "telegram", ExternalID: "42", Address: "420"})

	user, accounts := owner(t, ids)
	if again != first || user != first {
		t.Fatalf("pairing again returned %+v and Owner %+v, want the owner %+v", again, user, first)
	}
	want := []identity.Account{{Channel: "telegram", ExternalID: "42", Address: "420"}}
	if !slices.Equal(accounts, want) {
		t.Fatalf("the owner's accounts are %+v, want %+v", accounts, want)
	}
}

func TestAnUnknownAccountResolvesToNobody(t *testing.T) {
	ids := New(newPool(t))
	pair(t, ids, identity.Account{Channel: "telegram", ExternalID: "42", Address: "42"})

	if got, ok := resolve(t, ids, "telegram", "41"); ok {
		t.Fatalf("telegram 41 resolves to %+v, want nobody", got)
	}
}

func TestTheDatabaseRefusesASecondOwner(t *testing.T) {
	pool := newPool(t)
	ids := New(pool)
	pair(t, ids, identity.Account{Channel: "telegram", ExternalID: "42", Address: "42"})

	if _, err := pool.Exec(context.Background(), `INSERT INTO users (owner) VALUES (true)`); err == nil {
		t.Fatal("the database accepted a second owner")
	}
	var owners int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM users WHERE owner`).Scan(&owners); err != nil {
		t.Fatal(err)
	}
	if owners != 1 {
		t.Fatalf("the database holds %d owners, want 1", owners)
	}
}
