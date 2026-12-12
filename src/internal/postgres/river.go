package postgres

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/riverqueue/river/riverdriver/riverdatabasesql"
	"github.com/riverqueue/river/rivermigrate"
)

// deprecatedRiverVersion is the last version of River that deprecated applies
// with Atlas, without the river_migration table where River keeps its own.
const deprecatedRiverVersion = 8

// migrateRiver creates the tables of the queue with the migrator of River,
// and returns the versions it applied.
func migrateRiver(ctx context.Context, db *sql.DB) ([]string, error) {
	if err := adoptDeprecatedRiver(ctx, db); err != nil {
		return nil, fmt.Errorf("adopt the river tables of deprecated: %w", err)
	}
	migrator, err := rivermigrate.New(riverdatabasesql.New(db), nil)
	if err != nil {
		return nil, fmt.Errorf("river migrator: %w", err)
	}
	result, err := migrator.Migrate(ctx, rivermigrate.DirectionUp, nil)
	if err != nil {
		return nil, fmt.Errorf("migrate river: %w", err)
	}
	applied := make([]string, 0, len(result.Versions))
	for _, version := range result.Versions {
		applied = append(applied, fmt.Sprintf("river %03d", version.Version))
	}
	return applied, nil
}

// adoptDeprecatedRiver records the versions that deprecated already applied,
// so the migrator of River does not create its tables a second time. The
// table is the one River's version 5 leaves behind, with the name its primary
// key gets when the version renames the old table out of the way.
func adoptDeprecatedRiver(ctx context.Context, db *sql.DB) error {
	_, err := db.ExecContext(ctx, fmt.Sprintf(`
		DO $adopt$
		BEGIN
			IF to_regclass('river_job') IS NOT NULL AND to_regclass('river_migration') IS NULL THEN
				CREATE TABLE river_migration(
					line text NOT NULL,
					version bigint NOT NULL,
					created_at timestamptz NOT NULL DEFAULT NOW(),
					CONSTRAINT line_length CHECK (char_length(line) > 0 AND char_length(line) < 128),
					CONSTRAINT version_gte_1 CHECK (version >= 1),
					CONSTRAINT river_migration_pkey1 PRIMARY KEY (line, version)
				);
				INSERT INTO river_migration (line, version) SELECT 'main', generate_series(1, %d);
			END IF;
		END
		$adopt$`, deprecatedRiverVersion))
	return err
}
