package history_test

import (
	"context"
	"database/sql"
	"os"
	"strings"
	"testing"

	_ "modernc.org/sqlite"

	"github.com/cridiv/Eden/history"
	"github.com/cridiv/Eden/shared"
)

func TestOrderMigrationsNumericAndConflicts(t *testing.T) {
	migA := []shared.MigrationChange{
		{Path: "migrations/010_indexes.sql", Hash: "h10", OrderKey: "010_indexes.sql"},
		{Path: "migrations/002_init.sql", Hash: "h2", OrderKey: "002_init.sql"},
		{Path: "migrations/004_retry.sql", Hash: "h4a", OrderKey: "004_retry.sql"},
	}
	migB := []shared.MigrationChange{
		{Path: "migrations/002_init.sql", Hash: "h2", OrderKey: "002_init.sql"},     // identical duplicate -> deduped
		{Path: "migrations/005_jobs.sql", Hash: "h5", OrderKey: "005_jobs.sql"},     // clean addition
		{Path: "migrations/004_emails.sql", Hash: "h4b", OrderKey: "004_emails.sql"}, // colliding prefix 004 -> conflict!
	}

	ordered, conflicts := history.OrderMigrations(migA, migB)
	if len(conflicts) != 1 || conflicts[0].Kind != shared.ConflictMigration || conflicts[0].Target != "4" {
		t.Fatalf("expected 1 migration prefix conflict on slot 4, got %+v", conflicts)
	}
	if len(ordered) != 3 {
		t.Fatalf("expected 3 ordered migrations (002, 005, 010), got %+v", ordered)
	}
	wantOrder := []string{"migrations/002_init.sql", "migrations/005_jobs.sql", "migrations/010_indexes.sql"}
	for i, want := range wantOrder {
		if ordered[i].Path != want {
			t.Fatalf("ordered[%d] = %q, want %q", i, ordered[i].Path, want)
		}
	}
}

func TestBuildRowStatementParameterized(t *testing.T) {
	// INSERT with SQL-injection-like string stays safely inside Args.
	ins, err := history.BuildRowStatement(shared.RowChange{
		Table: "public.orders",
		PK:    map[string]any{"id": 2},
		Op:    shared.RowOpInsert,
		After: map[string]any{
			"id":     2,
			"status": "'); DROP TABLE orders; --",
			"total":  1500,
		},
	}, history.DialectPostgres)
	if err != nil {
		t.Fatalf("BuildRowStatement INSERT: %v", err)
	}
	wantIns := `INSERT INTO "public"."orders" ("id", "status", "total") VALUES ($1, $2, $3)`
	if ins.Query != wantIns {
		t.Fatalf("INSERT query = %q, want %q", ins.Query, wantIns)
	}
	if strings.Contains(ins.Query, "DROP TABLE") {
		t.Fatal("value must never be interpolated into SQL query")
	}
	if len(ins.Args) != 3 || ins.Args[1] != "'); DROP TABLE orders; --" {
		t.Fatalf("unexpected INSERT args: %+v", ins.Args)
	}

	// UPDATE with composite primary key.
	upd, err := history.BuildRowStatement(shared.RowChange{
		Table: "order_items",
		PK:    map[string]any{"order_id": 1, "line_no": 3},
		Op:    shared.RowOpUpdate,
		After: map[string]any{"order_id": 1, "line_no": 3, "qty": 5},
	}, history.DialectPostgres)
	if err != nil {
		t.Fatalf("BuildRowStatement UPDATE: %v", err)
	}
	wantUpd := `UPDATE "order_items" SET "qty" = $1 WHERE "line_no" = $2 AND "order_id" = $3`
	if upd.Query != wantUpd {
		t.Fatalf("UPDATE query = %q, want %q", upd.Query, wantUpd)
	}
	if len(upd.Args) != 3 || upd.Args[0] != 5 || upd.Args[1] != 3 || upd.Args[2] != 1 {
		t.Fatalf("unexpected UPDATE args: %+v", upd.Args)
	}

	// DELETE with primary key.
	del, err := history.BuildRowStatement(shared.RowChange{
		Table: "orders",
		PK:    map[string]any{"id": 9},
		Op:    shared.RowOpDelete,
	}, history.DialectPostgres)
	if err != nil {
		t.Fatalf("BuildRowStatement DELETE: %v", err)
	}
	if del.Query != `DELETE FROM "orders" WHERE "id" = $1` || len(del.Args) != 1 || del.Args[0] != 9 {
		t.Fatalf("unexpected DELETE stmt: %+v", del)
	}
}

func TestApplyDBMergeColumnMigrationPlusNewRows(t *testing.T) {
	ctx := context.Background()

	// Create a copy of the "base" application database.
	appDB, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	defer appDB.Close()

	baseSchema := `
		CREATE TABLE orders (
			id INTEGER PRIMARY KEY,
			status TEXT NOT NULL,
			total INTEGER NOT NULL
		);
		CREATE TABLE jobs (
			id INTEGER PRIMARY KEY,
			kind TEXT NOT NULL,
			status TEXT NOT NULL
		);
		INSERT INTO orders (id, status, total) VALUES (1, 'pending', 4200);
	`
	if _, err := appDB.ExecContext(ctx, baseSchema); err != nil {
		t.Fatalf("seed base schema: %v", err)
	}

	// Fork A adds column retry_count via migration 004_retry.sql.
	migrations := []history.MigrationScript{
		{
			Meta: shared.MigrationChange{Path: "migrations/004_retry.sql", Hash: "h004", OrderKey: "004_retry.sql"},
			SQL:  `ALTER TABLE orders ADD COLUMN retry_count INTEGER NOT NULL DEFAULT 0;`,
		},
	}

	// Fork B updates order #1, inserts order #2 (using the new retry_count column!), and inserts job #10.
	rows := []shared.RowChange{
		{
			Table:  "orders",
			PK:     map[string]any{"id": 1},
			Op:     shared.RowOpUpdate,
			Before: map[string]any{"id": 1, "status": "pending", "total": 4200},
			After:  map[string]any{"id": 1, "status": "processing", "total": 4200, "retry_count": 2},
		},
		{
			Table: "orders",
			PK:    map[string]any{"id": 2},
			Op:    shared.RowOpInsert,
			After: map[string]any{"id": 2, "status": "paid", "total": 1500},
		},
		{
			Table: "jobs",
			PK:    map[string]any{"id": 10},
			Op:    shared.RowOpInsert,
			After: map[string]any{"id": 10, "kind": "welcome_email", "status": "queued"},
		},
	}

	runner := history.NewSQLDBRunner(appDB, history.DialectQuestionMark)
	if err := history.ApplyDBMerge(ctx, runner, migrations, rows); err != nil {
		t.Fatalf("ApplyDBMerge: %v", err)
	}

	// Verify Fork A's migration AND Fork B's rows all applied together.
	var status1 string
	var retry1 int
	if err := appDB.QueryRowContext(ctx, `SELECT status, retry_count FROM orders WHERE id = 1`).Scan(&status1, &retry1); err != nil {
		t.Fatalf("query order 1: %v", err)
	}
	if status1 != "processing" || retry1 != 2 {
		t.Fatalf("order 1 = (%q, %d), want (processing, 2)", status1, retry1)
	}

	var status2 string
	var total2, retry2 int
	if err := appDB.QueryRowContext(ctx, `SELECT status, total, retry_count FROM orders WHERE id = 2`).Scan(&status2, &total2, &retry2); err != nil {
		t.Fatalf("query order 2: %v", err)
	}
	if status2 != "paid" || total2 != 1500 || retry2 != 0 {
		t.Fatalf("order 2 = (%q, %d, %d), want (paid, 1500, 0)", status2, total2, retry2)
	}

	var jobKind, jobStatus string
	if err := appDB.QueryRowContext(ctx, `SELECT kind, status FROM jobs WHERE id = 10`).Scan(&jobKind, &jobStatus); err != nil {
		t.Fatalf("query job 10: %v", err)
	}
	if jobKind != "welcome_email" || jobStatus != "queued" {
		t.Fatalf("job 10 = (%q, %q), want (welcome_email, queued)", jobKind, jobStatus)
	}
}

func TestApplyDBMergeRollsBackEntireTransactionOnError(t *testing.T) {
	ctx := context.Background()
	appDB, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	defer appDB.Close()

	if _, err := appDB.ExecContext(ctx, `
		CREATE TABLE orders (
			id INTEGER PRIMARY KEY,
			status TEXT NOT NULL,
			total INTEGER NOT NULL
		);
		INSERT INTO orders (id, status, total) VALUES (1, 'pending', 4200);
	`); err != nil {
		t.Fatalf("seed base: %v", err)
	}

	// First row succeeds, second row violates NOT NULL (missing required 'status' column) -> entire tx must roll back!
	rows := []shared.RowChange{
		{
			Table: "orders",
			PK:    map[string]any{"id": 2},
			Op:    shared.RowOpInsert,
			After: map[string]any{"id": 2, "status": "paid", "total": 1000},
		},
		{
			Table: "orders",
			PK:    map[string]any{"id": 3},
			Op:    shared.RowOpInsert,
			After: map[string]any{"id": 3, "total": 999}, // missing NOT NULL status
		},
	}

	runner := history.NewSQLDBRunner(appDB, history.DialectQuestionMark)
	if err := history.ApplyDBMerge(ctx, runner, nil, rows); err == nil {
		t.Fatal("expected NOT NULL constraint error, got nil")
	}

	// Order #2 must NOT exist because the transaction rolled back completely.
	var count int
	if err := appDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM orders`).Scan(&count); err != nil {
		t.Fatalf("count orders: %v", err)
	}
	if count != 1 {
		t.Fatalf("expected rollback leaving 1 order, found %d", count)
	}
}

func TestApplyDBMergePostgresOptional(t *testing.T) {
	dsn := os.Getenv("EDEN_TEST_PG_DSN")
	if dsn == "" {
		t.Skip("set EDEN_TEST_PG_DSN to run live Postgres db merge test")
	}
	ctx := context.Background()
	if err := history.ApplyDBMergePostgres(ctx, dsn, nil, nil, nil); err != nil {
		t.Fatalf("ApplyDBMergePostgres noop: %v", err)
	}
}
