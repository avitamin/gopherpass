package migrations

import _ "embed"

// Init001SQL contains the bootstrap schema for the MVP PostgreSQL storage.
//
//go:embed 001_init.sql
var Init001SQL string
