package migrations

import "fmt"

// credential is a row of the table credentials: what the sign-in of an engine handed to Duq.
type credential struct {
	Engine string
	Secret string
}

// secret is a row of the table secrets: a sealed value under its name.
type secret struct {
	Name  string
	Value []byte
}

// sealCredentials returns the rows of secrets that hold the rows of credentials: each under engine/<engine>, sealed
// by seal.
func sealCredentials(rows []credential, seal func(name, value string) ([]byte, error)) ([]secret, error) {
	out := make([]secret, 0, len(rows))
	for _, row := range rows {
		name := "engine/" + row.Engine
		value, err := seal(name, row.Secret)
		if err != nil {
			return nil, fmt.Errorf("seal %s: %w", name, err)
		}
		out = append(out, secret{Name: name, Value: value})
	}
	return out, nil
}
