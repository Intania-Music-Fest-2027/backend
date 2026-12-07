package migrations

import "embed"

// Pattern is * because go:embed fails when no file matches *.sql yet. goose reads only *.sql.
//
//go:embed *
var FS embed.FS
