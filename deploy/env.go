package deploy

import "strings"

// Variables returns the variables of the lines of text, the text of a .env.
func Variables(text string) map[string]string {
	vars := map[string]string{}
	for line := range strings.Lines(text) {
		if key, value, ok := variable(line); ok {
			vars[key] = value
		}
	}
	return vars
}

// Env returns the text of .env: the lines of .env.example, each variable with its value of vars.
func Env(vars map[string]string) string {
	var out strings.Builder
	for line := range strings.Lines(EnvExample) {
		if key, _, ok := variable(line); ok {
			line = key + "=" + vars[key] + "\n"
		}
		out.WriteString(line)
	}
	return out.String()
}

// variable returns the key and the value of a KEY=value line of .env; other lines are comments or empty.
func variable(line string) (key, value string, ok bool) {
	key, value, ok = strings.Cut(strings.TrimSuffix(line, "\n"), "=")
	return key, value, ok && !strings.HasPrefix(line, "#")
}
