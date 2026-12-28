//go:build linux && cgo

package voice

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
)

func ignoreKillErr(err error) error {
	if err == nil {
		return nil
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) ||
		errors.Is(err, os.ErrProcessDone) ||
		errors.Is(err, os.ErrClosed) ||
		errors.Is(err, syscall.ESRCH) ||
		errors.Is(err, syscall.EPIPE) {
		return nil
	}
	return err
}

func monitorAecSources() []string {
	return []string{"duq-echo-cancel-source", "mallard-echo-cancel-source", "echo-cancel-source"}
}

// ResolveTargets selects PipeWire echo-cancel capture and playback targets, failing fast if absent.
func ResolveTargets(nodeNames []string) (capture, playback string, err error) {
	if slices.Contains(nodeNames, "echo-cancel-capture") && slices.Contains(nodeNames, "echo-cancel-playback") {
		return "echo-cancel-capture", "echo-cancel-playback", nil
	}
	if slices.Contains(nodeNames, "echo-cancel-sink") {
		for _, src := range monitorAecSources() {
			if slices.Contains(nodeNames, src) {
				return src, "", nil
			}
		}
	}
	return "", "", errors.New("missing required PipeWire AEC nodes (echo-cancel-capture/echo-cancel-playback); raw ALSA fallback is forbidden")
}

// ParsePipeWireNodes extracts node.name values from `pw-cli ls Node` output.
func ParsePipeWireNodes(out string) []string {
	var names []string
	for line := range strings.SplitSeq(out, "\n") {
		if !strings.Contains(line, "node.name") {
			continue
		}
		_, val, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		names = append(names, strings.Trim(strings.TrimSpace(val), `"`))
	}
	return names
}

// ListPipeWireNodes queries PipeWire node names via `/usr/bin/pw-cli ls Node`.
func ListPipeWireNodes(ctx context.Context) ([]string, error) {
	out, err := exec.CommandContext(ctx, "/usr/bin/pw-cli", "ls", "Node").Output()
	if err != nil {
		return nil, err
	}
	return ParsePipeWireNodes(string(out)), nil
}

// PipeWireRecorder captures 16 kHz mono s16le PCM from a PipeWire echo-cancel source.
type PipeWireRecorder struct {
	Binary string
	Args   []string
	Target string
}

// Capture starts `pw-record` in its own process group and returns its stdout stream.
func (r *PipeWireRecorder) Capture(ctx context.Context) (io.ReadCloser, error) {
	bin := r.Binary
	if bin == "" {
		bin = "/usr/bin/pw-record"
	}
	args := r.Args
	if len(args) == 0 {
		args = []string{"--rate", strconv.Itoa(sampleRate), "--channels", "1", "--format", "s16"}
		if r.Target != "" {
			args = append(args, "--target", r.Target)
		}
		args = append(args, "-")
	}
	cmd := exec.CommandContext(ctx, bin, args...) //nolint:gosec // G204: Binary defaults to /usr/bin/pw-record and Target is resolved from pw-cli.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return &procReader{ReadCloser: stdout, cmd: cmd}, nil
}

type procReader struct {
	io.ReadCloser
	cmd  *exec.Cmd
	once sync.Once
}

func (p *procReader) Close() error {
	var err error
	p.once.Do(func() {
		var killErr error
		if p.cmd.Process != nil {
			killErr = ignoreKillErr(syscall.Kill(-p.cmd.Process.Pid, syscall.SIGKILL))
		}
		err = errors.Join(killErr, ignoreKillErr(p.ReadCloser.Close()), ignoreKillErr(p.cmd.Wait()))
	})
	return err
}

// PipeWirePlayer plays 16 kHz mono s16le PCM via `pw-play` with immediate SIGKILL flush on barge-in.
type PipeWirePlayer struct {
	Binary string
	Args   []string
	Target string
	mu     sync.Mutex
	cmd    *exec.Cmd
	stdin  io.WriteCloser
}

func (p *PipeWirePlayer) ensureStartedLocked(ctx context.Context) error {
	if p.cmd != nil && p.stdin != nil {
		return nil
	}
	bin := p.Binary
	if bin == "" {
		bin = "/usr/bin/pw-play"
	}
	args := p.Args
	if len(args) == 0 {
		args = []string{"--rate", strconv.Itoa(sampleRate), "--channels", "1", "--format", "s16", "--latency", "160ms"}
		if p.Target != "" {
			args = append(args, "--target", p.Target)
		}
		args = append(args, "-")
	}
	cmd := exec.CommandContext(ctx, bin, args...) //nolint:gosec // G204: Binary defaults to /usr/bin/pw-play and Target is resolved from pw-cli.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	p.cmd = cmd
	p.stdin = stdin
	return nil
}

// WritePCM writes decoded PCM to `pw-play`, restarting it if the pipe closed.
func (p *PipeWirePlayer) WritePCM(ctx context.Context, pcm []byte) error {
	if len(pcm) == 0 {
		return nil
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if err := p.ensureStartedLocked(ctx); err != nil {
		return err
	}
	if _, err := p.stdin.Write(pcm); err != nil {
		if flushErr := p.flushLocked(); flushErr != nil {
			return errors.Join(flushErr, err)
		}
		if err := p.ensureStartedLocked(ctx); err != nil {
			return err
		}
		_, writeErr := p.stdin.Write(pcm)
		return writeErr
	}
	return nil
}

// Flush kills the active `pw-play` process group immediately to clear PipeWire buffers on barge-in.
func (p *PipeWirePlayer) Flush() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.flushLocked()
}

func (p *PipeWirePlayer) flushLocked() error {
	if p.cmd == nil {
		return nil
	}
	var err error
	if p.stdin != nil {
		err = ignoreKillErr(p.stdin.Close())
		p.stdin = nil
	}
	if p.cmd.Process != nil {
		err = errors.Join(err, ignoreKillErr(syscall.Kill(-p.cmd.Process.Pid, syscall.SIGKILL)))
	}
	err = errors.Join(err, ignoreKillErr(p.cmd.Wait()))
	p.cmd = nil
	return err
}

// Close flushes and stops the player.
func (p *PipeWirePlayer) Close() error {
	return p.Flush()
}
