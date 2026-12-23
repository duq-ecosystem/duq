package packages_test

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net"
	"reflect"
	"slices"
	"strings"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/test/bufconn"

	"github.com/duq-ecosystem/duq/internal/child"
	"github.com/duq-ecosystem/duq/internal/connectors"
	"github.com/duq-ecosystem/duq/internal/connectors/packages"
	packagesv1 "github.com/duq-ecosystem/duq/internal/gen/duq/packages/v1"
)

// client returns a client of a server that runs packages by start in /packages, joined to it in memory.
func client(t *testing.T, start packages.Start) *packages.Client {
	t.Helper()
	lis := bufconn.Listen(1 << 20)
	srv := grpc.NewServer(grpc.WaitForHandlers(true))
	packagesv1.RegisterPackageServiceServer(srv, packages.NewServer("/packages", "/bin", start))
	done := make(chan error, 1)
	go func() { done <- srv.Serve(lis) }()
	conn, err := grpc.NewClient("passthrough:///packages",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return lis.DialContext(ctx) }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	c := packages.NewClient(conn)
	t.Cleanup(func() {
		if err := c.Close(); err != nil {
			t.Error(err)
		}
		srv.Stop()
		if err := <-done; err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			t.Error(err)
		}
	})
	return c
}

// echo returns a program that writes back what it reads until it is killed, which closes killed.
func echo(killed chan struct{}) *child.Process {
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	copied := make(chan error, 1)
	go func() {
		_, err := io.Copy(outW, inR)
		copied <- err
	}()
	return child.New(inW, outR,
		func() error {
			select {
			case <-killed:
			default:
				close(killed)
			}
			return nil
		},
		func() error {
			<-killed
			return errors.Join(inR.Close(), outW.Close())
		}, func(error) {})
}

// Pipeline: The command of each package type.
func TestTheCommandOfEachPackageType(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		pkg  connectors.Package
		want []string
	}{
		{
			connectors.Package{Type: connectors.NPM, Identifier: "@example/notes", Version: "1.2.0", Arguments: []string{"serve"}},
			[]string{"npx", "--yes", "@example/notes@1.2.0", "serve"},
		},
		{
			connectors.Package{Type: connectors.PyPI, Identifier: "notes-mcp", Version: "0.3.1", Arguments: []string{"--mode", "fast"}},
			[]string{"uvx", "--from", "notes-mcp==0.3.1", "notes-mcp", "--mode", "fast"},
		},
	} {
		t.Run(tt.pkg.Type, func(t *testing.T) {
			t.Parallel()
			started := make(chan packages.Command, 1)
			killed := make(chan struct{})
			c := client(t, func(c packages.Command, _ func(string)) (*child.Process, error) {
				started <- c
				return echo(killed), nil
			})
			program, err := c.Run(t.Context(), tt.pkg, map[string]string{"NOTES_KEY": "k"})
			if err != nil {
				t.Fatal(err)
			}
			got := <-started
			slices.Sort(got.Env)
			want := packages.Command{
				Args: tt.want, Dir: "/packages",
				Env: []string{"HOME=/packages", "NOTES_KEY=k", "PATH=/bin", "npm_config_update_notifier=false"},
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("the service started %+v; want %+v", got, want)
			}
			if err := program.Close(); err != nil {
				t.Error(err)
			}
			<-killed
		})
	}
}

// Pipeline: A package of another type is not run.
func TestAPackageOfAnotherTypeIsNotRun(t *testing.T) {
	t.Parallel()
	c := client(t, func(packages.Command, func(string)) (*child.Process, error) {
		t.Error("the service started a program")
		return nil, errors.New("not run")
	})
	program, err := c.Run(t.Context(), connectors.Package{Type: "oci", Identifier: "x", Version: "1"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	const want = "Duq runs no package of the type oci"
	if _, err := io.ReadAll(program); err == nil || err.Error() != want {
		t.Errorf("reading the program = %v; want %q", err, want)
	}
}

// The input and the output of a program are carried whole, longer than one message included, and Close ends it.
func TestTheInputAndTheOutputOfAProgramAreCarried(t *testing.T) {
	t.Parallel()
	killed := make(chan struct{})
	c := client(t, func(packages.Command, func(string)) (*child.Process, error) { return echo(killed), nil })
	program, err := c.Run(t.Context(), connectors.Package{Type: connectors.NPM}, nil)
	if err != nil {
		t.Fatal(err)
	}
	long := strings.Repeat("x", 5<<20) + "\n"
	go func() {
		if _, err := io.WriteString(program, long); err != nil {
			t.Errorf("writing to the program: %v", err)
		}
	}()
	read := bufio.NewReader(program)
	if got, err := read.ReadString('\n'); err != nil || got != long {
		t.Errorf("reading the program = %d bytes, %v; want the %d written", len(got), err, len(long))
	}
	if err := program.Close(); err != nil {
		t.Error(err)
	}
	<-killed
	if _, err := read.ReadByte(); !errors.Is(err, io.EOF) {
		t.Errorf("reading a closed program = %v; want io.EOF", err)
	}
}

// ended returns a program that wrote output and exited with the error exit.
func ended(output string, exit error) *child.Process {
	_, inW := io.Pipe()
	return child.New(inW, io.NopCloser(strings.NewReader(output)), func() error { return nil }, func() error { return exit }, func(error) {})
}

// A program that ended by itself is told with the end of its error output, or with how it exited.
func TestAProgramThatEndedIsToldWithItsLastWords(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("ы", 3000)
	for _, tt := range []struct {
		name  string
		lines []string
		exit  error
		want  string
	}{
		{"words", []string{"npm error 404", "no such package"}, errors.New("exit status 1"), "npm error 404\nno such package"},
		{"long", []string{long, "end"}, nil, long[:2*1996] + "\nend"},
		{"silent", nil, errors.New("exit status 7"), "exit status 7"},
		{"silent and well", nil, nil, "it wrote no error"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			c := client(t, func(_ packages.Command, line func(string)) (*child.Process, error) {
				for _, l := range tt.lines {
					line(l)
				}
				return ended("hello", tt.exit), nil
			})
			program, err := c.Run(t.Context(), connectors.Package{Type: connectors.PyPI}, nil)
			if err != nil {
				t.Fatal(err)
			}
			output, err := io.ReadAll(program)
			if want := (connectors.PackageEndedError{Output: tt.want}); string(output) != "hello" || !errors.Is(err, want) {
				t.Errorf("reading the program = %q, %v; want hello and %v", output, err, want)
			}
		})
	}
}

func TestAProgramThatDoesNotStartIsTold(t *testing.T) {
	t.Parallel()
	c := client(t, func(packages.Command, func(string)) (*child.Process, error) { return nil, errors.New("no npx") })
	program, err := c.Run(t.Context(), connectors.Package{Type: connectors.NPM}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.ReadAll(program); err == nil || err.Error() != "no npx" {
		t.Errorf("reading the program = %v; want no npx", err)
	}
}

func TestAStartWhoseContextEndedIsItsError(t *testing.T) {
	t.Parallel()
	c := client(t, func(packages.Command, func(string)) (*child.Process, error) { return ended("", nil), nil })
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := c.Run(ctx, connectors.Package{Type: connectors.NPM}, nil); !errors.Is(err, context.Canceled) {
		t.Errorf("Run in an ended context = %v; want context.Canceled", err)
	}
}
