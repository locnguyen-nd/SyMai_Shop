// Package migrations nhúng các file goose SQL vào binary.
package migrations

import "embed"

// FS chứa các file *.sql.
//
//go:embed *.sql
var FS embed.FS
