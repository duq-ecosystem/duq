package packages

import (
	"cmp"
	"context"
	"errors"
	"io"
	"os/exec"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/duq-ecosystem/duq/internal/child"
	"github.com/duq-ecosystem/duq/internal/connectors"
	packagesv1 "github.com/duq-ecosystem/duq/internal/gen/duq/packages/v1"
)

// Command is the program of a package: its arguments, the first being its name, its environment and its directory.
type Command struct {
	Args, Env []string
	Dir       string
}

// Start starts the program of the command, which gives line every line of its error output.
type Start func(c Command, line func(string)) (*child.Process, error)

// Spawn is the Start of a program on this machine, whose name is found on the PATH of this program.
func Spawn(c Command, line func(string)) (*child.Process, error) {
	cmd := exec.Command(c.Args[0], c.Args[1:]...) //nolint:gosec,noctx // the program is npx or uvx, and Run ends it.
	cmd.Env, cmd.Dir = c.Env, c.Dir
	return child.Start(cmd, line, func(error) {})
}

// Server runs packages.
type Server struct {
	packagesv1.UnimplementedPackageServiceServer
	dir, path string
	start     Start
}

// NewServer returns the server that runs packages by start, in the directory dir, which is their home too, with path
// as their PATH.
func NewServer(dir, path string, start Start) *Server {
	return &Server{dir: dir, path: path, start: start}
}

// command returns the command of the package, or an error for a type Duq does not run.
func (s *Server) command(p *packagesv1.Package) (Command, error) {
	c := Command{Dir: s.dir, Env: []string{"PATH=" + s.path, "HOME=" + s.dir, "npm_config_update_notifier=false"}}
	switch p.GetType() {
	case connectors.NPM:
		c.Args = []string{"npx", "--yes", p.GetIdentifier() + "@" + p.GetVersion()}
	case connectors.PyPI:
		c.Args = []string{"uvx", "--from", p.GetIdentifier() + "==" + p.GetVersion(), p.GetIdentifier()}
	default:
		return Command{}, status.Errorf(codes.InvalidArgument, "Duq runs no package of the type %s", p.GetType())
	}
	c.Args = append(c.Args, p.GetArguments()...)
	for name, value := range p.GetVariables() {
		c.Env = append(c.Env, name+"="+value)
	}
	return c, nil
}

// Run runs the package of the first request and carries its input and output until it ends, which it tells, or the
// call does, which kills it. It returns once the program has exited.
func (s *Server) Run(stream grpc.BidiStreamingServer[packagesv1.RunRequest, packagesv1.RunResponse]) error {
	first, err := stream.Recv()
	if err != nil {
		return err
	}
	c, err := s.command(first.GetPackage())
	if err != nil {
		return err
	}
	var words tail
	program, err := s.start(c, words.add)
	if err != nil {
		return status.Error(codes.FailedPrecondition, err.Error())
	}
	ended := make(chan error, 1)
	context.AfterFunc(stream.Context(), func() { ended <- program.Kill() })
	go feed(stream, program.Stdin)
	if err := carry(stream, program.Stdout); err != nil {
		// The call ended, which kills the program.
		return errors.Join(err, <-ended, program.Stop())
	}
	exit := program.Err()
	if err := program.Stop(); err != nil {
		return err
	}
	if words == "" && exit != nil {
		words = tail(exit.Error())
	}
	return stream.Send(&packagesv1.RunResponse{Event: &packagesv1.RunResponse_End{End: &packagesv1.End{
		ErrorOutput: cmp.Or(string(words), "it wrote no error"),
	}}})
}

// feed writes the input the stream brings to stdin until either ends. A program that takes no more input tells it by
// its end.
func feed(stream grpc.BidiStreamingServer[packagesv1.RunRequest, packagesv1.RunResponse], stdin io.Writer) {
	for {
		req, err := stream.Recv()
		if err != nil {
			return
		}
		if _, err := stdin.Write(req.GetInput()); err != nil {
			return
		}
	}
}

// carry sends what stdout gives to the stream until the end of stdout, and returns the error of the stream.
func carry(stream grpc.BidiStreamingServer[packagesv1.RunRequest, packagesv1.RunResponse], stdout io.Reader) error {
	buffer := make([]byte, piece)
	for {
		n, err := stdout.Read(buffer)
		if n > 0 {
			sent := stream.Send(&packagesv1.RunResponse{Event: &packagesv1.RunResponse_Output{Output: buffer[:n]}})
			if sent != nil {
				return sent
			}
		}
		if err != nil {
			return stream.Context().Err()
		}
	}
}

// tailLength is the most characters kept of a program's error output.
const tailLength = 2000

// tail is the end of a program's error output, of at most tailLength characters.
type tail string

// add adds the line.
func (t *tail) add(line string) {
	if *t != "" {
		line = "\n" + line
	}
	text := []rune(string(*t) + line)
	*t = tail(text[max(0, len(text)-tailLength):])
}
