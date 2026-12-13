//go:build cgo

package repository

import (
	"errors"

	"github.com/mattn/go-sqlite3"
)

// IsSQLiteBusy matches storage contention, including SQLITE_BUSY_SNAPSHOT.
func IsSQLiteBusy(err error) bool {
	var cause sqlite3.Error
	return errors.As(err, &cause) && (cause.Code == sqlite3.ErrBusy || cause.Code == sqlite3.ErrLocked)
}
