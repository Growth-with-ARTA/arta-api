// Package migrations embeds the SQL migrations into the binary.
package migrations

import "embed"

// FS holds every *.sql file in this folder.
//
//go:embed *.sql
var FS embed.FS
