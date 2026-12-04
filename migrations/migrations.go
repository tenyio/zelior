package migrations

import (
	"context"
	"database/sql"
	"embed"
	"errors"

	"github.com/pressly/goose/v3"
)

//go:embed *.sql
var Files embed.FS

var ErrPending = errors.New("database migrations are pending")

func CheckApplied(ctx context.Context, db *sql.DB, provider *goose.Provider) error {
	// Avoid letting Goose initialize its version table from a readiness probe.
	var tracked bool
	if err := db.QueryRowContext(ctx, `SELECT to_regclass($1) IS NOT NULL`, goose.DefaultTablename).Scan(&tracked); err != nil {
		return err
	}
	if !tracked {
		return ErrPending
	}
	pending, err := provider.HasPending(ctx)
	if err != nil {
		return err
	}
	if pending {
		return ErrPending
	}
	return nil
}
