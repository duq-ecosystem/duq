package environment_test

import (
	"strings"
	"testing"

	"github.com/duq-ecosystem/duq/internal/environment"
)

// Inner is embedded by exported: the parser reads the fields of an embedded struct.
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
