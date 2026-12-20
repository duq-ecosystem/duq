package deploy

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// composeFile is the part of compose.yaml the tests read.
type composeFile struct {
	Services map[string]composeService `yaml:"services"`
	Volumes  map[string]any            `yaml:"volumes"`
}

type composeService struct {
	Command     []string                     `yaml:"command"`
	Profiles    []string                     `yaml:"profiles"`
	Environment map[string]string            `yaml:"environment"`
	Volumes     []yaml.Node                  `yaml:"volumes"`
	Networks    []string                     `yaml:"networks"`
	DependsOn   map[string]composeDependency `yaml:"depends_on"`
	Ports       []string                     `yaml:"ports"`
}

type composeDependency struct {
	Condition string `yaml:"condition"`
	Required  *bool  `yaml:"required"`
}

// parsedCompose returns the embedded compose.yaml, parsed.
func parsedCompose(t *testing.T) composeFile {
	t.Helper()
	var f composeFile
	if err := yaml.Unmarshal([]byte(Compose), &f); err != nil {
		t.Fatal(err)
	}
	return f
}

// mountTargets returns the paths in the container of the volumes of s, short or long syntax.
func mountTargets(t *testing.T, s composeService) []string {
	t.Helper()
	var targets []string
	for _, v := range s.Volumes {
		switch v.Kind { //nolint:exhaustive // every other kind is the long syntax.
		case yaml.ScalarNode:
			var short string
			if err := v.Decode(&short); err != nil {
				t.Fatal(err)
			}
			targets = append(targets, short)
		default:
			var long struct {
				Source string `yaml:"source"`
				Target string `yaml:"target"`
			}
			if err := v.Decode(&long); err != nil {
				t.Fatal(err)
			}
			targets = append(targets, long.Source+":"+long.Target)
		}
	}
	return targets
}

func TestWithoutARuntimeTheStackHasNoServiceEngine(t *testing.T) {
	t.Parallel()
	f := parsedCompose(t)
	engine, ok := f.Services["engine"]
	if !ok {
		t.Fatal("compose.yaml has no service engine")
	}
	if !slices.Equal(engine.Command, []string{"engine"}) {
		t.Errorf("the service engine runs %q, want the command engine", engine.Command)
	}
	if !slices.Equal(engine.Profiles, []string{"runtime"}) {
		t.Errorf("the service engine has the profiles %q, want runtime", engine.Profiles)
	}
	want := []string{"${DUQ_ENGINE_RUNTIME:?}:/opt/duq/engine/runtime", "engine-data:/var/lib/duq/engine"}
	if got := mountTargets(t, engine); !slices.Equal(got, want) {
		t.Errorf("the service engine mounts %q, want %q", got, want)
	}
	if got := mountTargets(t, f.Services["duq"]); len(got) != 0 {
		t.Errorf("the service duq mounts %q, want nothing", got)
	}
	dependency, ok := f.Services["duq"].DependsOn["engine"]
	if !ok || dependency.Condition != "service_healthy" || dependency.Required == nil || *dependency.Required {
		t.Errorf("the service duq depends on engine as %+v, want service_healthy and required: false", dependency)
	}
}

func TestTheRuntimesServiceIsGivenFiveVariablesAndOneNetwork(t *testing.T) {
	t.Parallel()
	f := parsedCompose(t)
	engine := f.Services["engine"]
	names := make([]string, 0, len(engine.Environment))
	for name := range engine.Environment {
		names = append(names, name)
	}
	slices.Sort(names)
	want := []string{"DUQ_ENGINE", "DUQ_ENGINE_COMMAND", "DUQ_ENGINE_DIR", "DUQ_ENGINE_GRPC_ADDR", "DUQ_ENGINE_TIMEOUT"}
	if !slices.Equal(names, want) {
		t.Errorf("the service engine is given %q, want exactly %q", names, want)
	}
	if !slices.Equal(engine.Networks, []string{"runtime"}) {
		t.Errorf("the service engine is on the networks %q, want runtime only", engine.Networks)
	}
	if slices.Contains(f.Services["postgres"].Networks, "runtime") {
		t.Error("the service postgres is on the network runtime")
	}
	if !slices.Equal(f.Services["duq"].Networks, []string{"default", "runtime"}) {
		t.Errorf("the service duq is on the networks %q, want default and runtime", f.Services["duq"].Networks)
	}
}

func TestTheCoresPortsArePublishedOnTheLoopbackOnly(t *testing.T) {
	t.Parallel()
	duq := parsedCompose(t).Services["duq"]
	want := []string{"127.0.0.1:${DUQ_HTTP_PORT:?}:8080", "127.0.0.1:${DUQ_NODES_PORT:?}:9090",
		"127.0.0.1:${DUQ_PUBLIC_PORT:?}:8081"}
	if !slices.Equal(duq.Ports, want) {
		t.Errorf("the service duq publishes %q, want %q", duq.Ports, want)
	}
	for name, want := range map[string]string{"DUQ_NODES_ADDR": ":9090", "DUQ_PUBLIC_ADDR": ":8081"} {
		if addr := duq.Environment[name]; addr != want {
			t.Errorf("the service duq is given %s %q, want %s", name, addr, want)
		}
	}
}

func TestTheCoreIsGivenTheNameOfTheServersNode(t *testing.T) {
	t.Parallel()
	if name := parsedCompose(t).Services["duq"].Environment["DUQ_NODE_NAME"]; name != "${DUQ_NODE_NAME:?}" {
		t.Errorf("the service duq is given DUQ_NODE_NAME %q, want ${DUQ_NODE_NAME:?}", name)
	}
}

func TestTheCoreIsGivenNoNodeKey(t *testing.T) {
	t.Parallel()
	if _, ok := parsedCompose(t).Services["duq"].Environment["DUQ_NODE_KEY"]; ok {
		t.Error("compose.yaml gives the service duq DUQ_NODE_KEY")
	}
}

func TestTheEmbeddedStackNamesNoBroker(t *testing.T) {
	t.Parallel()
	f := parsedCompose(t)
	if _, ok := f.Services["nats"]; ok {
		t.Error("compose.yaml has the service nats")
	}
	if _, ok := f.Volumes["nats-data"]; ok {
		t.Error("compose.yaml has the volume nats-data")
	}
	var names []string
	for _, s := range f.Services {
		for name := range s.Environment {
			names = append(names, name)
		}
	}
	for _, m := range regexp.MustCompile(`\$\{([A-Za-z0-9_]+)`).FindAllStringSubmatch(Compose, -1) {
		names = append(names, m[1])
	}
	for line := range strings.Lines(EnvExample) {
		if name, _, ok := strings.Cut(line, "="); ok && !strings.HasPrefix(line, "#") {
			names = append(names, name)
		}
	}
	for _, name := range names {
		if strings.Contains(name, "NATS") {
			t.Errorf("the variable %s names NATS", name)
		}
	}
}

func TestTheCoreIsGivenTheVariablesOfTheConnectors(t *testing.T) {
	t.Parallel()
	duq := parsedCompose(t).Services["duq"]
	for _, name := range []string{"DUQ_MCP_REGISTRY_URL", "DUQ_CONNECTORS_SEARCH_LIMIT", "DUQ_CONNECTORS_TIMEOUT"} {
		if got := duq.Environment[name]; got != "${"+name+":?}" {
			t.Errorf("the service duq is given %s %q, want ${%s:?}", name, got, name)
		}
		if value, ok := exampleValue(name); !ok || value == "" {
			t.Errorf("deploy/.env.example has %s=%q, %v; want a value", name, value, ok)
		}
	}
}
