// Package agents holds the lead agent and the domains (A-17, A-21). A domain is a directory <name>/ with domain.json
// (a one-line description and the domain's tool servers) and agent.md (the instructions of its specialist), or with
// domain.json naming a runner, a tool server that runs the specialist itself. The built-in domains are embedded from
// domains/; more are read from a directory at start.
package agents

import (
	"bytes"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strings"

	"github.com/duq-ecosystem/duq/internal/engine"
)

// name is the form of the name of a domain and of a tool server.
var name = regexp.MustCompile(`^[a-z][a-z0-9-]{0,31}$`)

//go:embed lead.md
var lead string

//go:embed domains
var builtIn embed.FS

// Agent is the specialist of one domain.
type Agent struct {
	Name         string
	Description  string
	Instructions string
	Tools        []engine.ToolServer
	// Runner, when not nil, is the tool server that runs the domain's specialist itself; its Name is the domain's
	// name, and Instructions and Tools are empty.
	Runner *engine.ToolServer
}

// Set is the lead's instructions and every domain.
type Set struct {
	specialists map[string]Agent
}

// domainFile is the content of domain.json.
type domainFile struct {
	Description string `json:"description"`
	Tools       []struct {
		Name      string `json:"name"`
		URL       string `json:"url"`
		SecretEnv string `json:"secret_env"`
	} `json:"tools"`
	Runner *struct {
		URL       string `json:"url"`
		SecretEnv string `json:"secret_env"`
	} `json:"runner"`
}

// Load reads the built-in domains and then every directory of dir. The secret of a tool server is read with getenv.
func Load(dir string, getenv func(string) string) (Set, error) {
	set := Set{specialists: map[string]Agent{}}
	builtInDomains, err := fs.Sub(builtIn, "domains")
	if err != nil {
		return Set{}, err
	}
	if err := set.read(builtInDomains, getenv); err != nil {
		return Set{}, err
	}
	builtInNames := slices.Collect(maps.Keys(set.specialists))
	added := Set{specialists: map[string]Agent{}}
	if err := added.read(os.DirFS(dir), getenv); err != nil {
		return Set{}, err
	}
	for n, a := range added.specialists {
		if slices.Contains(builtInNames, n) {
			return Set{}, fmt.Errorf("domain %s: built in", n)
		}
		set.specialists[n] = a
	}
	return set, nil
}

// read adds every directory of fsys as a domain.
func (s Set) read(fsys fs.FS, getenv func(string) string) error {
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			return fmt.Errorf("domain %s: not a directory", entry.Name())
		}
		a, err := readDomain(fsys, entry.Name(), getenv)
		if err != nil {
			return fmt.Errorf("domain %s: %w", entry.Name(), err)
		}
		s.specialists[a.Name] = a
	}
	return nil
}

// readDomain reads the domain directory n of fsys.
func readDomain(fsys fs.FS, n string, getenv func(string) string) (Agent, error) {
	if !name.MatchString(n) || n == engine.NodeToolServer {
		return Agent{}, fmt.Errorf("the name does not match %s or is %s", name, engine.NodeToolServer)
	}
	data, err := fs.ReadFile(fsys, n+"/domain.json")
	if err != nil {
		return Agent{}, fmt.Errorf("domain.json: %w", err)
	}
	var file domainFile
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&file); err != nil {
		return Agent{}, fmt.Errorf("domain.json: %w", err)
	}
	if strings.TrimSpace(file.Description) == "" || strings.ContainsAny(file.Description, "\r\n") {
		return Agent{}, errors.New("domain.json: description is not one non-empty line")
	}
	a := Agent{Name: n, Description: file.Description}
	if file.Runner != nil {
		return withRunner(fsys, a, file, getenv)
	}
	instructions, err := fs.ReadFile(fsys, n+"/agent.md")
	if err != nil {
		return Agent{}, fmt.Errorf("agent.md: %w", err)
	}
	a.Instructions = strings.TrimSpace(string(instructions))
	if a.Instructions == "" {
		return Agent{}, errors.New("agent.md: empty")
	}
	for _, tool := range file.Tools {
		if !name.MatchString(tool.Name) || tool.Name == engine.NodeToolServer {
			return Agent{}, fmt.Errorf("tool server %s: the name does not match %s or is %s", tool.Name, name, engine.NodeToolServer)
		}
		if slices.ContainsFunc(a.Tools, func(s engine.ToolServer) bool { return s.Name == tool.Name }) {
			return Agent{}, fmt.Errorf("tool server %s: named twice", tool.Name)
		}
		server, err := toolServer(tool.Name, tool.URL, tool.SecretEnv, getenv)
		if err != nil {
			return Agent{}, fmt.Errorf("tool server %s: %w", tool.Name, err)
		}
		a.Tools = append(a.Tools, server)
	}
	return a, nil
}

// withRunner completes a domain whose specialist runs behind its runner: it has neither agent.md nor tools.
func withRunner(fsys fs.FS, a Agent, file domainFile, getenv func(string) string) (Agent, error) {
	_, err := fs.Stat(fsys, a.Name+"/agent.md")
	switch {
	case err == nil:
		return Agent{}, errors.New("runner: agent.md is not allowed")
	case !errors.Is(err, fs.ErrNotExist):
		return Agent{}, fmt.Errorf("agent.md: %w", err)
	}
	if file.Tools != nil {
		return Agent{}, errors.New("runner: tools are not allowed")
	}
	runner, err := toolServer(a.Name, file.Runner.URL, file.Runner.SecretEnv, getenv)
	if err != nil {
		return Agent{}, fmt.Errorf("runner: %w", err)
	}
	a.Runner = &runner
	return a, nil
}

// toolServer checks url and reads the secret named by secretEnv, when there is one.
func toolServer(serverName, serverURL, secretEnv string, getenv func(string) string) (engine.ToolServer, error) {
	u, err := url.Parse(serverURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return engine.ToolServer{}, errors.New("url is not an http or https URL with a host")
	}
	server := engine.ToolServer{Name: serverName, URL: serverURL}
	if secretEnv != "" {
		server.Secret = getenv(secretEnv)
		if server.Secret == "" {
			return engine.ToolServer{}, fmt.Errorf("%s is not set", secretEnv)
		}
	}
	return server, nil
}

// Specialist returns the specialist of the domain named n.
func (s Set) Specialist(n string) (Agent, bool) {
	a, ok := s.specialists[n]
	return a, ok
}

// LeadSystem returns the system text of the lead's session: its instructions, an empty line, and one line
// "- <name>: <description>" per domain, sorted by name.
func (s Set) LeadSystem() string {
	var b strings.Builder
	b.WriteString(strings.TrimSpace(lead))
	b.WriteString("\n")
	for _, n := range slices.Sorted(maps.Keys(s.specialists)) {
		fmt.Fprintf(&b, "\n- %s: %s", n, s.specialists[n].Description)
	}
	return b.String()
}
