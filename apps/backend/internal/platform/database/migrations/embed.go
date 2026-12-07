package migrations

import "embed"

// Files contains every ordered PostgreSQL migration compiled into the
// migration command. Production deployments therefore execute the exact SQL
// versioned with the backend binary.
//
//go:embed *.sql
var Files embed.FS
