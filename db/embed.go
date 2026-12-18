// Package schema exposes db/schema.sql so tests can build databases from the
// same source of truth that sqlc and atlas use.
package schema

import _ "embed"

// SQL is the contents of schema.sql.
//
//go:embed schema.sql
var SQL string
