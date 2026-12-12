package postgres_test

import (
	"database/sql"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/luigimenezes13/OpenFinance/src/internal/postgres"
	"github.com/luigimenezes13/OpenFinance/src/internal/postgres/postgrestest"
)

func TestMigrate(t *testing.T) {
	db := postgrestest.NewEmpty(t)

	files := []string{"0001_init.sql", "0002_portfolio.sql", "0003_benchmark_rates.sql", "0004_portfolio_fee_assessments.sql", "0005_portfolio_investor_profiles.sql", "0006_outbox_events.sql", "0007_agent_suggestions.sql"}
	river := []string{"river 001", "river 002", "river 003", "river 004", "river 005", "river 006", "river 007", "river 008"}
	for _, want := range [][]string{slices.Concat(files, river), nil} {
		got, err := postgres.Migrate(t.Context(), db)
		if err != nil {
			t.Fatalf("Migrate() error = %v, want nil", err)
		}
		if diff := cmp.Diff(want, got); diff != "" {
			t.Errorf("Migrate() mismatch (-want +got):\n%s", diff)
		}
	}
}

// TestMigrateMatchesDeprecated proves that both versions can use one database:
// the tables of deprecated are the same in both, and the later migrations only
// add the tables of src, which deprecated does not have.
func TestMigrateMatchesDeprecated(t *testing.T) {
	old := postgrestest.NewEmpty(t)
	applyDeprecated(t, old)
	want := schema(t, old)
	if len(want) == 0 {
		t.Fatal("deprecated created no tables")
	}
	if got := addedTables(want); len(got) != 0 {
		t.Fatalf("deprecated has tables of src, so leaving them out hides a difference: %v", got)
	}

	src := schema(t, postgrestest.New(t))
	if diff := cmp.Diff(want, deprecatedTables(src)); diff != "" {
		t.Errorf("new database differs from deprecated (-deprecated +src):\n%s", diff)
	}

	if _, err := postgres.Migrate(t.Context(), old); err != nil {
		t.Fatalf("Migrate(deprecated database) error = %v, want nil", err)
	}
	migrated := schema(t, old)
	if diff := cmp.Diff(want, deprecatedTables(migrated)); diff != "" {
		t.Errorf("Migrate changed the deprecated database (-before +after):\n%s", diff)
	}
	if diff := cmp.Diff(addedTables(src), addedTables(migrated)); diff != "" {
		t.Errorf("tables of src on the deprecated database differ (-new database +deprecated database):\n%s", diff)
	}
}

func deprecatedTables(lines []string) []string {
	return slices.DeleteFunc(slices.Clone(lines), isAddedBySrc)
}

func addedTables(lines []string) []string {
	return slices.DeleteFunc(slices.Clone(lines), func(line string) bool { return !isAddedBySrc(line) })
}

// isAddedBySrc names river_migration too: deprecated applies the SQL of River
// with Atlas, without the table where River keeps its own versions.
func isAddedBySrc(line string) bool {
	return slices.ContainsFunc([]string{"portfolio_", "benchmark_rates ", "outbox_events ", "agent_suggestions ", "river_migration "}, func(prefix string) bool {
		return strings.HasPrefix(line, prefix)
	})
}

func applyDeprecated(t *testing.T, db *sql.DB) {
	t.Helper()
	for _, dir := range []string{"financialtracking", "identity", "river"} {
		files, err := filepath.Glob("../../../deprecated/migrations/" + dir + "/*.sql")
		if err != nil {
			t.Fatalf("list %s migrations: %v", dir, err)
		}
		for _, file := range files {
			script, err := os.ReadFile(file)
			if err != nil {
				t.Fatalf("read migration: %v", err)
			}
			for _, step := range riverSteps(string(script)) {
				if _, err := db.ExecContext(t.Context(), step); err != nil {
					t.Fatalf("apply %s: %v", file, err)
				}
			}
		}
	}
}

// riverSteps splits the SQL of River into its versions, as psql and Atlas run
// them: a value added to an enum is only usable after its own transaction.
func riverSteps(script string) []string {
	var steps []string
	for _, version := range strings.Split(script, "-- River main migration") {
		steps = append(steps, "--"+version)
	}
	return steps
}

// schema describes the columns, constraints and indexes of the product tables.
func schema(t *testing.T, db *sql.DB) []string {
	t.Helper()
	rows, err := db.QueryContext(t.Context(), `
		SELECT line FROM (
			SELECT format('%s column %s %s %s notnull=%s default=%s', a.attrelid::regclass, a.attnum, a.attname,
				format_type(a.atttypid, a.atttypmod), a.attnotnull, pg_get_expr(d.adbin, d.adrelid)) AS line
			FROM pg_attribute a
			JOIN pg_class c ON c.oid = a.attrelid AND c.relkind = 'r' AND c.relnamespace = 'public'::regnamespace
			LEFT JOIN pg_attrdef d ON d.adrelid = a.attrelid AND d.adnum = a.attnum
			WHERE a.attnum > 0 AND NOT a.attisdropped
			UNION ALL
			SELECT format('%s constraint %s %s', conrelid::regclass, conname, pg_get_constraintdef(oid))
			FROM pg_constraint WHERE connamespace = 'public'::regnamespace
			UNION ALL
			SELECT format('%s index %s', tablename, indexdef) FROM pg_indexes WHERE schemaname = 'public'
		) AS s
		WHERE line NOT LIKE 'schema_migrations %'
		ORDER BY line`)
	if err != nil {
		t.Fatalf("read schema: %v", err)
	}
	defer rows.Close()

	var lines []string
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			t.Fatalf("read schema: %v", err)
		}
		lines = append(lines, line)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("read schema: %v", err)
	}
	return lines
}
