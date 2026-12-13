//go:build !cgo

package repository

// The SQLite driver is unavailable in PostgreSQL-only builds.
func IsSQLiteBusy(error) bool { return false }
