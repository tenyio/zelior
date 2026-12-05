package app

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"

	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/lock"

	"zelior/internal/config"
	"zelior/migrations"
)

func newMigrationProvider(db *sql.DB, opts ...goose.ProviderOption) (*goose.Provider, error) {
	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrations.Files, opts...)
	if err != nil {
		return nil, fmt.Errorf("initialize database migrations: %w", err)
	}
	return provider, nil
}

func runMigrations(ctx context.Context, log *slog.Logger, cfg config.Config) error {
	_, db, err := openDatabase(cfg.Database.URL)
	if err != nil {
		return err
	}
	defer db.Close()

	locker, err := lock.NewPostgresSessionLocker()
	if err != nil {
		return fmt.Errorf("initialize database migration lock: %w", err)
	}
	provider, err := newMigrationProvider(db, goose.WithSessionLocker(locker))
	if err != nil {
		return err
	}
	applied, err := provider.Up(ctx)
	if err != nil {
		return fmt.Errorf("apply migrations: %w", err)
	}
	log.Info("migrations complete", "applied", len(applied))
	return nil
}
