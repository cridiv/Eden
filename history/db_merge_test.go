package history

import (
	"testing"

	"github.com/cridiv/Eden/shared"
)

func TestOrderMigrationsSortsAndDeduplicates(t *testing.T) {
	migrations := []shared.MigrationChange{
		{Path: "migrations/010_a.sql", Hash: "hash-10", OrderKey: "010_a.sql"},
		{Path: "migrations/002_b.sql", Hash: "hash-2", OrderKey: "002_b.sql"},
	}
	ordered, conflicts := OrderMigrations(migrations, []shared.MigrationChange{
		{Path: "migrations/002_b.sql", Hash: "hash-2", OrderKey: "002_b.sql"},
	})
	if len(conflicts) != 0 {
		t.Fatalf("conflicts = %+v, want none", conflicts)
	}
	if len(ordered) != 2 {
		t.Fatalf("ordered count = %d, want 2: %+v", len(ordered), ordered)
	}
	if ordered[0].Path != "migrations/002_b.sql" || ordered[1].Path != "migrations/010_a.sql" {
		t.Fatalf("migration order = [%s, %s], want 002 then 010", ordered[0].Path, ordered[1].Path)
	}
}

func TestOrderMigrationsConflictsOnDuplicateSlot(t *testing.T) {
	ordered, conflicts := OrderMigrations(
		[]shared.MigrationChange{{Path: "migrations/004_retry.sql", Hash: "hash-a", OrderKey: "004_retry.sql"}},
		[]shared.MigrationChange{{Path: "migrations/004_email.sql", Hash: "hash-b", OrderKey: "004_email.sql"}},
	)
	if len(ordered) != 0 {
		t.Fatalf("ordered = %+v, want both conflicting migrations excluded", ordered)
	}
	if len(conflicts) != 1 {
		t.Fatalf("conflicts = %+v, want one slot conflict", conflicts)
	}
	if conflicts[0].Kind != shared.ConflictMigration || conflicts[0].Target != "4" {
		t.Fatalf("conflict = %+v, want migration conflict for slot 4", conflicts[0])
	}
}
