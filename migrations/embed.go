package migrations

import _ "embed"

// Init001SQL contains the bootstrap schema for the MVP PostgreSQL storage.
//
//go:embed 001_init.sql
var Init001SQL string

// UsersEncryptionSalt002SQL contains the additive migration for legacy users rows.
//
//go:embed 002_users_encryption_salt.sql
var UsersEncryptionSalt002SQL string
