package postgres

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"io/fs"
	"path"
)

//go:embed migrations/*.sql
var migrations embed.FS

// Migrate applies the migrations that db does not have yet, in name order and
// one transaction each, then the versions of River's queue, and returns their
// names.
func Migrate(ctx context.Context, db *sql.DB) ([]string, error) {
	applied, err := migrateFiles(ctx, db)
	if err != nil {
		return applied, err
	}
	river, err := migrateRiver(ctx, db)
	return append(applied, river...), err
}

func migrateFiles(ctx context.Context, db *sql.DB) ([]string, error) {
	_, err := db.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			name       text        NOT NULL PRIMARY KEY,
			applied_at timestamptz NOT NULL DEFAULT now()
		)`)
	if err != nil {
		return nil, fmt.Errorf("create schema_migrations: %w", err)
	}

	files, err := fs.Glob(migrations, "migrations/*.sql")
	if err != nil {
		return nil, fmt.Errorf("list migrations: %w", err)
	}
	var applied []string
	for _, file := range files {
		name := path.Base(file)
		ok, err := migrate(ctx, db, name)
		if err != nil {
			return applied, fmt.Errorf("apply %s: %w", name, err)
		}
		if ok {
			applied = append(applied, name)
		}
	}
	return applied, nil
}

// migrate reports whether it applied the file. Inserting the name first makes a
// second process wait for the first one and then skip the file.
func migrate(ctx context.Context, db *sql.DB, name string) (bool, error) {
	script, err := migrations.ReadFile("migrations/" + name)
	if err != nil {
		return false, err
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()

	res, err := tx.ExecContext(ctx, `INSERT INTO schema_migrations (name) VALUES ($1) ON CONFLICT DO NOTHING`, name)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil || n == 0 {
		return false, err
	}
	if _, err := tx.ExecContext(ctx, string(script)); err != nil {
		return false, err
	}
	return true, tx.Commit()
}
