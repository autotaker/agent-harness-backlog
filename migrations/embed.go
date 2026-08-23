// Package migrations contains the numbered SQL migrations embedded in the binary.
package migrations

import "embed"

// FS exposes the migration files to the migration runner.
//
//go:embed *.sql
var FS embed.FS
