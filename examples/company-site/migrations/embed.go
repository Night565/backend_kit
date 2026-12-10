// Package migrations embeds the example application's SQL migrations so they
// can be applied from the compiled binary.
package migrations

import "embed"

// FS contains every .sql file in this directory.
//
//go:embed *.sql
var FS embed.FS
