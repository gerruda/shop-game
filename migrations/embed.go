// Package migrations embeds the SQL schema so the binary can bootstrap a database
// without depending on files on disk.
package migrations

import _ "embed"

//go:embed 001_init.sql
var Schema string
