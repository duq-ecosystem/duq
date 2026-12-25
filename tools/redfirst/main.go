// Command redfirst refuses a change of code that no test shows: a feat, an improve or a fix that changes code is
// accepted only with a test that fails on the code before it. It lays the tests of the change over that code, in a
// worktree of its own, and runs the packages of theirs there.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

func main() {
	base := flag.String("base", "origin/master", "the branch the change is for")
	head := flag.String("head", "HEAD", "the commit or the tree with the change")
	message := flag.String("message", "", "the file of the message of the commit to be made; the messages since the base otherwise")
	flag.Parse()
	var text []byte
	var err error
	if *message != "" {
		text, err = os.ReadFile(*message)
	}
	if err == nil {
		err = check(context.Background(), ".", *base, *head, string(text), os.Stdout)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "redfirst:", err)
		os.Exit(1)
	}
}

// kind is what a file is to the check.
type kind int

const (
	other kind = iota
	// production is code a test shows.
	production
	// test is a file of tests, run on the code before the change.
	test
	// support is what tests are made with, laid over that code beside them.
	support
	// unrun is a file of tests that need more than the toolchain, Docker or the speech service: it counts and is not run.
	unrun
)

// part is a part of the repository with a language of its own.
type part struct {
	kind func(path string) kind
	// run returns the command that runs the tests of the files, paths from the root of the worktree tree.
	run func(ctx context.Context, repo, tree string, files []string) (*exec.Cmd, error)
}

var parts = map[string]part{
	"go":    {kind: goKind, run: goTests},
	"web":   {kind: webKind, run: webTests},
	"voice": {kind: voiceKind},
}

// goKind returns the kind of a file of the Go module: the doubles and the contracts of a port are in a package whose
// name ends in test.
func goKind(file string) kind {
	dirs := strings.Split(path.Dir(file), "/")
	outside := !slices.Contains([]string{"cmd", "internal", "test"}, dirs[0])
	switch {
	case outside || strings.HasPrefix(file, "internal/gen/"):
		return other
	case slices.Contains(dirs, "testdata"):
		return support
	case strings.HasPrefix(file, "test/integration/") || strings.HasPrefix(file, "test/compose/"):
		return unrun
	case strings.HasSuffix(file, "_test.go"):
		return test
	case !strings.HasSuffix(file, ".go"):
		return other
	case slices.ContainsFunc(dirs, func(dir string) bool { return strings.HasSuffix(dir, "test") }):
		return support
	}
	return production
}

func webKind(file string) kind {
	switch {
	case !strings.HasPrefix(file, "web/src/") || strings.HasPrefix(file, "web/src/gen/") || !strings.HasSuffix(file, ".ts") && !strings.HasSuffix(file, ".tsx"):
		return other
	case strings.Contains(path.Base(file), ".test."):
		return test
	}
	return production
}

func voiceKind(file string) kind {
	switch {
	case !strings.HasPrefix(file, "voice/") || strings.HasPrefix(file, "voice/src/duq_voice/gen/") || !strings.HasSuffix(file, ".py"):
		return other
	case strings.HasPrefix(file, "voice/tests/"):
		return unrun
	}
	return production
}

// goTests runs the short tests of the packages of the files.
func goTests(ctx context.Context, _, tree string, files []string) (*exec.Cmd, error) {
	args := []string{"test", "-short", "-count=1"}
	for _, file := range files {
		if dir := "./" + path.Dir(file); !slices.Contains(args, dir) {
			args = append(args, dir)
		}
	}
	return in(ctx, tree, "go", args...), nil
}

// webTests runs the files with the modules installed in the repository.
func webTests(ctx context.Context, repo, tree string, files []string) (*exec.Cmd, error) {
	modules, err := filepath.Abs(filepath.Join(repo, "web", "node_modules"))
	if err != nil {
		return nil, err
	}
	if _, err := os.Stat(modules); err != nil {
		return nil, fmt.Errorf("the modules of web are not installed: %w", err)
	}
	if err := os.Symlink(modules, filepath.Join(tree, "web", "node_modules")); err != nil {
		return nil, err
	}
	args := []string{"vitest", "run"}
	for _, file := range files {
		args = append(args, strings.TrimPrefix(file, "web/"))
	}
	return in(ctx, filepath.Join(tree, "web"), "npx", args...), nil
}

func in(ctx context.Context, dir, name string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	return cmd
}

// git returns what git answers in the directory.
func git(ctx context.Context, dir string, args ...string) (string, error) {
	out, err := in(ctx, dir, "git", args...).Output()
	if failed, ok := errors.AsType[*exec.ExitError](err); ok {
		return "", fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, failed.Stderr)
	}
	return string(out), err
}

// released matches the subject of a commit whose change the owner observes.
var released = regexp.MustCompile(`(?m)^(feat|improve|fix)\(`)

// check reports the parts whose code the change from base to head changes without a test that fails on the code
// before it. The change is told by message, or by the messages of its commits when it is empty.
func check(ctx context.Context, repo, base, head, message string, out io.Writer) error {
	tip := head
	if message != "" {
		tip = "HEAD"
	}
	before, err := git(ctx, repo, "merge-base", base, tip)
	if err != nil {
		return err
	}
	before = strings.TrimSpace(before)
	if head, err = git(ctx, repo, "rev-parse", "--verify", head); err != nil {
		return err
	}
	head = strings.TrimSpace(head)
	if message == "" {
		if message, err = git(ctx, repo, "log", "--format=%s", before+".."+head); err != nil {
			return err
		}
	} else {
		message, _, _ = strings.Cut(message, "\n")
	}
	if !released.MatchString(message) {
		return nil
	}
	changed, err := git(ctx, repo, "diff", "--name-only", "-z", "--no-renames", before, head)
	if err != nil {
		return err
	}
	deleted, err := git(ctx, repo, "diff", "--name-only", "-z", "--no-renames", "--diff-filter=D", before, head)
	if err != nil {
		return err
	}
	c := change{repo: repo, before: before, head: head, files: list(changed), deleted: list(deleted)}
	var failed error
	for name := range parts {
		if err := c.shown(ctx, name, out); err != nil {
			failed = errors.Join(failed, fmt.Errorf("%s: %w", name, err))
		}
	}
	return failed
}

func list(paths string) []string {
	return slices.DeleteFunc(strings.Split(paths, "\x00"), func(p string) bool { return p == "" })
}

// change is a change of the repository: its files, those it deletes among them.
type change struct {
	repo, before, head string
	files, deleted     []string
}

// of returns the files of the kind in the part.
func (c change) of(p part, k kind) []string {
	return slices.DeleteFunc(slices.Clone(c.files), func(file string) bool { return p.kind(file) != k })
}

// shown returns why the code the change has in the part is not shown by a test that fails without it.
func (c change) shown(ctx context.Context, name string, out io.Writer) error {
	p := parts[name]
	code := c.of(p, production)
	if len(code) == 0 {
		return nil
	}
	gone := func(file string) bool { return slices.Contains(c.deleted, file) }
	tests, unrunnable := slices.DeleteFunc(c.of(p, test), gone), slices.DeleteFunc(c.of(p, unrun), gone)
	switch {
	case len(tests) == 0 && len(unrunnable) == 0:
		return fmt.Errorf("the code is changed without a test: %s; write the test that fails first", strings.Join(code, ", "))
	case len(tests) == 0:
		_, err := fmt.Fprintf(out, "%s: not run here: %s\n", name, strings.Join(unrunnable, ", "))
		return err
	}
	said, err := c.old(ctx, p, tests)
	if _, failed := errors.AsType[*exec.ExitError](err); failed && ctx.Err() == nil {
		_, err := fmt.Fprintf(out, "%s: the tests fail on the old code, as they must:\n%s\n", name, said)
		return err
	}
	if err != nil {
		return err
	}
	return fmt.Errorf("the tests of the change pass on the old code, so they do not show it: %s", strings.Join(tests, ", "))
}

// old runs the tests of the part over the code before the change and returns what they said: the error of the command
// is an exec.ExitError when they failed.
func (c change) old(ctx context.Context, p part, tests []string) (said []byte, err error) {
	parent, err := os.MkdirTemp("", "redfirst-")
	if err != nil {
		return nil, err
	}
	tree := filepath.Join(parent, "tree")
	defer func() {
		_, removed := git(context.WithoutCancel(ctx), c.repo, "worktree", "remove", "--force", tree)
		if cleaned := errors.Join(removed, os.RemoveAll(parent)); cleaned != nil {
			err = cleaned
		}
	}()
	if _, err := git(ctx, c.repo, "worktree", "add", "-q", "--detach", tree, c.before); err != nil {
		return nil, err
	}
	if err := c.lay(ctx, tree, slices.Concat(c.of(p, test), c.of(p, support))); err != nil {
		return nil, err
	}
	cmd, err := p.run(ctx, c.repo, tree, tests)
	if err != nil {
		return nil, err
	}
	return cmd.CombinedOutput()
}

// lay writes the files, as the change has them, into the worktree tree, and removes those it deletes.
func (c change) lay(ctx context.Context, tree string, files []string) error {
	kept := slices.DeleteFunc(slices.Clone(files), func(file string) bool { return slices.Contains(c.deleted, file) })
	for _, file := range files {
		if err := os.Remove(filepath.Join(tree, file)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	if len(kept) == 0 {
		return nil
	}
	_, err := git(ctx, tree, append([]string{"checkout", "-q", c.head, "--"}, kept...)...)
	return err
}
