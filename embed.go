// Package duq holds the files of the repository that an installed machine needs, so that it needs no checkout.
package duq

import _ "embed"

// Compose is the text of compose.yaml.
//
//go:embed compose.yaml
var Compose string

// EnvExample is the text of .env.example.
//
//go:embed .env.example
var EnvExample string

// Models is the text of models.json, the table of models by level.
//
//go:embed models.json
var Models []byte
