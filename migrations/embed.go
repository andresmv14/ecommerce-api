// Package migrations empaqueta el esquema versionado dentro del binario, para

package migrations

import "embed"

//go:embed *.sql
var FS embed.FS
