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
		t.Errorf("Parse(TEST_NAME=n TEST_PORT=7 OTHER=x) = %v and read %+v; want nil and {Name:n Inner:{Port:7}}", err, cfg)
	}
}

// Pipeline: A configuration error names its variable as before.
func TestParseNamesAVariableThatDoesNotParse(t *testing.T) {
	t.Parallel()
	var cfg exported

	err := environment.Parse(lookup(map[string]string{"TEST_NAME": "n", "TEST_PORT": "seven"}), &cfg)

	if err == nil || !strings.HasPrefix(err.Error(), "TEST_PORT: ") {
		t.Errorf("Parse(TEST_NAME=n TEST_PORT=seven) = %v; want an error that starts with %q", err, "TEST_PORT: ")
	}
}

func TestParseNamesAMissingVariable(t *testing.T) {
	t.Parallel()
	var cfg exported

	err := environment.Parse(lookup(map[string]string{"TEST_PORT": "7"}), &cfg)

	if err == nil || !strings.Contains(err.Error(), "TEST_NAME") {
		t.Errorf("Parse(TEST_PORT=7) = %v; want an error that names TEST_NAME", err)
	}
}

// Pipeline: Every failed variable is named in one error.
func TestParseNamesEveryVariableThatDoesNotParse(t *testing.T) {
	t.Parallel()
	var cfg struct {
		Port  int `env:"TEST_PORT"`
		Limit int `env:"TEST_LIMIT"`
	}

	err := environment.Parse(lookup(map[string]string{"TEST_PORT": "seven", "TEST_LIMIT": "eight"}), &cfg)

	if err == nil || !strings.Contains(err.Error(), "TEST_PORT: ") || !strings.Contains(err.Error(), "TEST_LIMIT: ") {
		t.Errorf("Parse(TEST_PORT=seven TEST_LIMIT=eight) = %v; want an error that names TEST_PORT and TEST_LIMIT", err)
	}
}

// nested holds a variable of a named struct field, not embedded.
type nested struct {
	Name  string `env:"TEST_NAME"`
	Inner Inner
}

// Pipeline: A variable of a nested struct that does not parse is named.
func TestParseNamesAVariableOfANestedStructThatDoesNotParse(t *testing.T) {
	t.Parallel()
	var cfg nested

	err := environment.Parse(lookup(map[string]string{"TEST_NAME": "n", "TEST_PORT": "seven"}), &cfg)

	if err == nil || !strings.HasPrefix(err.Error(), "TEST_PORT: ") {
		t.Errorf("Parse(TEST_NAME=n TEST_PORT=seven) of a nested struct = %v; want an error that starts with %q", err, "TEST_PORT: ")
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
		t.Errorf("Parse of a struct with the unexported field inner = %v; want %q", err, want)
	}
	if cfg.Name != "" || cfg.inner.Port != 0 {
		t.Errorf("Parse of a struct with the unexported field inner read %+v; want nothing read", cfg)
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
		{values: map[string]string{"DUQ_X": "0", "DUQ_Y": "1"}, want: "DUQ_X: not above zero: 0"},
		{values: map[string]string{"DUQ_X": "-1", "DUQ_Y": "0"}, want: "DUQ_X: not above zero: -1\nDUQ_Y: not above zero: 0"},
		{values: map[string]string{"DUQ_X": "1", "DUQ_Y": "-3"}, want: "DUQ_Y: not above zero: -3"},
	} {
		var cfg positives
		if err := environment.Parse(lookup(c.values), &cfg); err == nil || err.Error() != c.want {
			t.Errorf("Parse(%v) = %v; want %q", c.values, err, c.want)
		}
	}
	var cfg positives
	if err := environment.Parse(lookup(map[string]string{"DUQ_X": "1", "DUQ_Y": "2"}), &cfg); err != nil {
		t.Errorf("Parse(DUQ_X=1 DUQ_Y=2) = %v; want nil", err)
	}
}

// checked holds a variable of each type whose value is checked when it is read.
type checked struct {
	Count   environment.NonNegative  `env:"DUQ_COUNT"`
	Path    environment.AbsolutePath `env:"DUQ_PATH"`
	Address environment.WebAddress   `env:"DUQ_ADDRESS"`
	Wait    environment.Seconds      `env:"DUQ_WAIT"`
	Origin  environment.Origin       `env:"DUQ_ORIGIN"`
}

func TestParseRefusesAValueOfTheWrongFormWhenItIsRead(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		variable, value, want string
	}{
		{variable: "DUQ_COUNT", value: "-1", want: "DUQ_COUNT: below zero: -1"},
		{variable: "DUQ_PATH", value: "bin/x", want: "DUQ_PATH: not an absolute path: bin/x"},
		{variable: "DUQ_ADDRESS", value: "registry", want: `DUQ_ADDRESS: not an absolute http or https address: "registry"`},
		{variable: "DUQ_ADDRESS", value: "ftp://host", want: `DUQ_ADDRESS: not an absolute http or https address: "ftp://host"`},
		{variable: "DUQ_WAIT", value: "0", want: "DUQ_WAIT: not above zero: 0"},
		{variable: "DUQ_ORIGIN", value: "https://duq.example/x", want: `DUQ_ORIGIN: not https://<host> without a path: "https://duq.example/x"`},
		{variable: "DUQ_ORIGIN", value: "http://duq.example", want: `DUQ_ORIGIN: not https://<host> without a path: "http://duq.example"`},
		{variable: "DUQ_ORIGIN", value: "duq.example", want: `DUQ_ORIGIN: not https://<host> without a path: "duq.example"`},
	} {
		var cfg checked
		if err := environment.Parse(lookup(map[string]string{c.variable: c.value}), &cfg); err == nil || err.Error() != c.want {
			t.Errorf("Parse(%s=%s) = %v; want %q", c.variable, c.value, err, c.want)
		}
	}
	var cfg checked
	values := map[string]string{
		"DUQ_COUNT": "0", "DUQ_PATH": "/bin/x", "DUQ_ADDRESS": "https://host/v0", "DUQ_WAIT": "3", "DUQ_ORIGIN": "https://duq.example",
	}
	if err := environment.Parse(lookup(values), &cfg); err != nil {
		t.Fatalf("Parse(%v) = %v; want nil", values, err)
	}
	if cfg.Count != 0 || cfg.Path != "/bin/x" || cfg.Address != "https://host/v0" || cfg.Wait.Duration() != 3*time.Second ||
		cfg.Origin != "https://duq.example" {
		t.Errorf("Parse(%v) read %+v; want {Count:0 Path:/bin/x Address:https://host/v0 Wait:3s Origin:https://duq.example}", values, cfg)
	}
}

func TestNameIsTheVariableOfAFieldByItsTag(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ field, got, want string }{
		{field: "exported.Name", got: environment.Name(func(c *exported) *string { return &c.Name }), want: "TEST_NAME"},
		{field: "exported.Port", got: environment.Name(func(c *exported) *int { return &c.Port }), want: "TEST_PORT"},
		{field: "checked.Wait", got: environment.Name(func(c *checked) *environment.Seconds { return &c.Wait }), want: "DUQ_WAIT"},
	} {
		if c.got != c.want {
			t.Errorf("Name of %s = %q; want %q", c.field, c.got, c.want)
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
		{key: "DUQ_B", want: "x=y", ok: true}, {key: "DUQ_EMPTY", want: "", ok: true}, {key: "DUQ_C", want: "", ok: false},
	} {
		if got, ok := value(c.key); got != c.want || ok != c.ok {
			t.Errorf("Lookup(DUQ_A=1 DUQ_B=x=y DUQ_EMPTY=)(%q) = %q, %v; want %q, %v", c.key, got, ok, c.want, c.ok)
		}
	}
}
