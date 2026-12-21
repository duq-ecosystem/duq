package environment_test

import (
	"strings"
	"testing"
	"time"

	"github.com/duq-ecosystem/duq/internal/environment"
)

// exported is a configuration struct that embeds Inner: the parser reads the fields of an embedded struct.
type exported struct {
	Name string `env:"TEST_NAME,required,notEmpty"`
	Inner
}

// Inner holds a variable of an embedded struct.
type Inner struct {
	Port int `env:"TEST_PORT,required,notEmpty"`
}

func lookup(values map[string]string) func(string) (string, bool) {
	return func(key string) (string, bool) {
		value, ok := values[key]
		return value, ok
	}
}

func TestParseReadsTheVariablesOfTheStructAndOfTheStructsItEmbeds(t *testing.T) {
	t.Parallel()
	var cfg exported

	err := environment.Parse(lookup(map[string]string{"TEST_NAME": "n", "TEST_PORT": "7", "OTHER": "x"}), &cfg)

	if err != nil || cfg.Name != "n" || cfg.Port != 7 {
		t.Errorf("Parse = %+v, %v; want {n 7}, nil", cfg, err)
	}
}

func TestParseNamesAVariableThatDoesNotParse(t *testing.T) {
	t.Parallel()
	var cfg exported

	err := environment.Parse(lookup(map[string]string{"TEST_NAME": "n", "TEST_PORT": "seven"}), &cfg)

	if err == nil || !strings.HasPrefix(err.Error(), "TEST_PORT: ") {
		t.Errorf("Parse = %v, want an error that starts with TEST_PORT: ", err)
	}
}

func TestParseNamesAMissingVariable(t *testing.T) {
	t.Parallel()
	var cfg exported

	err := environment.Parse(lookup(map[string]string{"TEST_PORT": "7"}), &cfg)

	if err == nil || !strings.Contains(err.Error(), "TEST_NAME") {
		t.Errorf("Parse = %v, want an error that names TEST_NAME", err)
	}
}

func TestParseNamesEveryVariableThatDoesNotParse(t *testing.T) {
	t.Parallel()
	var cfg struct {
		Port  int `env:"TEST_PORT"`
		Limit int `env:"TEST_LIMIT"`
	}

	err := environment.Parse(lookup(map[string]string{"TEST_PORT": "seven", "TEST_LIMIT": "eight"}), &cfg)

	if err == nil || !strings.Contains(err.Error(), "TEST_PORT: ") || !strings.Contains(err.Error(), "TEST_LIMIT: ") {
		t.Errorf("Parse = %v, want an error that names TEST_PORT and TEST_LIMIT", err)
	}
}

// hidden holds a variable the reader cannot reach: its struct field is not exported.
type hidden struct {
	Name  string `env:"TEST_NAME"`
	inner Inner
}

// Pipeline: A variable the reader cannot reach refuses its struct.
func TestParseRefusesAStructWithAVariableItCannotReach(t *testing.T) {
	t.Parallel()
	var cfg hidden

	err := environment.Parse(lookup(map[string]string{"TEST_NAME": "n", "TEST_PORT": "7"}), &cfg)

	if want := "inner: not exported, so its variables are not read"; err == nil || err.Error() != want {
		t.Errorf("Parse = %v, want %s", err, want)
	}
	if cfg.Name != "" || cfg.inner.Port != 0 {
		t.Errorf("Parse read %+v, want nothing read", cfg)
	}
}

// positives holds variables that must be above zero, one of them in an embedded struct.
type positives struct {
	X environment.Positive `env:"DUQ_X,required,notEmpty"`
	Embedded
}

// Embedded holds a variable that must be above zero in an embedded struct.
type Embedded struct {
	Y environment.Positive `env:"DUQ_Y,required,notEmpty"`
}

// Pipeline: A variable that must be above zero is refused where it is read.
func TestParseRefusesAVariableThatIsNotAboveZero(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		values map[string]string
		want   string
	}{
		{map[string]string{"DUQ_X": "0", "DUQ_Y": "1"}, "DUQ_X: not above zero: 0"},
		{map[string]string{"DUQ_X": "-1", "DUQ_Y": "0"}, "DUQ_X: not above zero: -1\nDUQ_Y: not above zero: 0"},
		{map[string]string{"DUQ_X": "1", "DUQ_Y": "-3"}, "DUQ_Y: not above zero: -3"},
	} {
		var cfg positives
		if err := environment.Parse(lookup(c.values), &cfg); err == nil || err.Error() != c.want {
			t.Errorf("Parse(%v) = %v, want %s", c.values, err, c.want)
		}
	}
	var cfg positives
	if err := environment.Parse(lookup(map[string]string{"DUQ_X": "1", "DUQ_Y": "2"}), &cfg); err != nil {
		t.Errorf("Parse of values above zero = %v, want nil", err)
	}
}

// checked holds a variable of each type whose value is checked when it is read.
type checked struct {
	Count   environment.NonNegative  `env:"DUQ_COUNT"`
	Path    environment.AbsolutePath `env:"DUQ_PATH"`
	Address environment.WebAddress   `env:"DUQ_ADDRESS"`
	Wait    environment.Seconds      `env:"DUQ_WAIT"`
}

func TestParseRefusesAValueOfTheWrongFormWhenItIsRead(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		variable, value, want string
	}{
		{"DUQ_COUNT", "-1", "DUQ_COUNT: below zero: -1"},
		{"DUQ_PATH", "bin/x", "DUQ_PATH: not an absolute path: bin/x"},
		{"DUQ_ADDRESS", "registry", `DUQ_ADDRESS: not an absolute http or https address: "registry"`},
		{"DUQ_ADDRESS", "ftp://host", `DUQ_ADDRESS: not an absolute http or https address: "ftp://host"`},
		{"DUQ_WAIT", "0", "DUQ_WAIT: not above zero: 0"},
	} {
		var cfg checked
		if err := environment.Parse(lookup(map[string]string{c.variable: c.value}), &cfg); err == nil || err.Error() != c.want {
			t.Errorf("Parse of %s=%s = %v, want %s", c.variable, c.value, err, c.want)
		}
	}
	var cfg checked
	values := map[string]string{"DUQ_COUNT": "0", "DUQ_PATH": "/bin/x", "DUQ_ADDRESS": "https://host/v0", "DUQ_WAIT": "3"}
	if err := environment.Parse(lookup(values), &cfg); err != nil {
		t.Fatalf("Parse of right values = %v, want nil", err)
	}
	if cfg.Count != 0 || cfg.Path != "/bin/x" || cfg.Address != "https://host/v0" || cfg.Wait.Duration() != 3*time.Second {
		t.Errorf("Parse read %+v", cfg)
	}
}

func TestNameIsTheVariableOfAFieldByItsTag(t *testing.T) {
	t.Parallel()
	for got, want := range map[string]string{
		environment.Name(func(c *exported) any { return &c.Name }): "TEST_NAME",
		environment.Name(func(c *exported) any { return &c.Port }): "TEST_PORT",
		environment.Name(func(c *checked) any { return &c.Wait }):  "DUQ_WAIT",
	} {
		if got != want {
			t.Errorf("Name = %q, want %q", got, want)
		}
	}
}

func TestLookupReadsTheValueOfAVariableOfTheLines(t *testing.T) {
	t.Parallel()
	value := environment.Lookup([]string{"DUQ_A=1", "DUQ_B=x=y", "DUQ_EMPTY="})
	for _, c := range []struct {
		key, want string
		ok        bool
	}{
		{"DUQ_B", "x=y", true}, {"DUQ_EMPTY", "", true}, {"DUQ_C", "", false},
	} {
		if got, ok := value(c.key); got != c.want || ok != c.ok {
			t.Errorf("Lookup(%s) = %q, %v; want %q, %v", c.key, got, ok, c.want, c.ok)
		}
	}
}
