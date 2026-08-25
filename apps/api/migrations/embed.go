package migrations

import "embed"

// Files contains immutable SQL migration files.
//
//go:embed *.sql
var Files embed.FS
