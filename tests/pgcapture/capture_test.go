package pgcapture_test

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/cridiv/Eden/history/pgcapture"
	"github.com/cridiv/Eden/shared"
)

type fakeBackend struct {
	walLevel   string
	tables     []pgcapture.TableInfo
	slots      map[string]bool
	currentLSN string
	changes    []pgcapture.SlotChange
	advancedTo string
	closed     bool
}

func newFakeBackend() *fakeBackend {
	return &fakeBackend{
		walLevel:   "logical",
		slots:      make(map[string]bool),
		currentLSN: "0/16B3700",
	}
}

func (f *fakeBackend) WALLevel(context.Context) (string, error) { return f.walLevel, nil }
func (f *fakeBackend) TableMetadata(context.Context) ([]pgcapture.TableInfo, error) {
	return f.tables, nil
}
func (f *fakeBackend) SlotExists(_ context.Context, name string) (bool, error) {
	return f.slots[name], nil
}
func (f *fakeBackend) CreateLogicalSlot(_ context.Context, name string) (string, error) {
	f.slots[name] = true
	return f.currentLSN, nil
}
func (f *fakeBackend) CurrentLSN(context.Context) (string, error) { return f.currentLSN, nil }
func (f *fakeBackend) PeekChanges(context.Context, string) ([]pgcapture.SlotChange, error) {
	return f.changes, nil
}
func (f *fakeBackend) AdvanceSlot(_ context.Context, _ string, upto string) error {
	f.advancedTo = upto
	return nil
}
func (f *fakeBackend) Close(context.Context) error {
	f.closed = true
	return nil
}

func TestParseLSNAndCompare(t *testing.T) {
	cmp, err := pgcapture.CompareLSN("0/16B3700", "0/16B3748")
	if err != nil || cmp != -1 {
		t.Fatalf("expected -1, got cmp=%d err=%v", cmp, err)
	}
	cmp, err = pgcapture.CompareLSN("1/0000001", "0/FFFFFFFF")
	if err != nil || cmp != 1 {
		t.Fatalf("expected 1 across upper 32-bit boundary, got cmp=%d err=%v", cmp, err)
	}
	cmp, err = pgcapture.CompareLSN("0/16B3748", "0/16B3748")
	if err != nil || cmp != 0 {
		t.Fatalf("expected 0, got cmp=%d err=%v", cmp, err)
	}
	if _, err := pgcapture.ParseLSN("bad-lsn"); err == nil {
		t.Fatal("expected error for invalid LSN")
	}
}

func TestParseTestDecodingLines(t *testing.T) {
	// Transaction markers return nil without error.
	if op, err := pgcapture.ParseTestDecodingLine("BEGIN 42"); err != nil || op != nil {
		t.Fatalf("BEGIN expected nil, got op=%+v err=%v", op, err)
	}
	if op, err := pgcapture.ParseTestDecodingLine("COMMIT 42"); err != nil || op != nil {
		t.Fatalf("COMMIT expected nil, got op=%+v err=%v", op, err)
	}

	// INSERT with escaped single quotes, int, bool, null, float, jsonb.
	insLine := `table public.jobs: INSERT: id[integer]:10 kind[text]:'welcome''s email' active[boolean]:true note[text]:null score[numeric]:9.5 meta[jsonb]:'{"tries":2}'`
	op, err := pgcapture.ParseTestDecodingLine(insLine)
	if err != nil || op == nil {
		t.Fatalf("parse INSERT: op=%+v err=%v", op, err)
	}
	if op.Table != "jobs" || op.Op != shared.RowOpInsert {
		t.Fatalf("unexpected INSERT header: %+v", op)
	}
	if op.After["id"] != int64(10) || op.After["kind"] != "welcome's email" || op.After["active"] != true || op.After["note"] != nil || op.After["score"] != float64(9.5) {
		t.Fatalf("unexpected INSERT values: %+v", op.After)
	}
	meta, ok := op.After["meta"].(map[string]any)
	if !ok || meta["tries"] != float64(2) {
		t.Fatalf("unexpected jsonb value: %#v", op.After["meta"])
	}

	// UPDATE with REPLICA IDENTITY FULL (old-key + new-tuple).
	updLine := `table public.orders: UPDATE: old-key: id[integer]:1 status[text]:'pending' total[integer]:4200 new-tuple: id[integer]:1 status[text]:'paid' total[integer]:4200`
	upd, err := pgcapture.ParseTestDecodingLine(updLine)
	if err != nil || upd == nil {
		t.Fatalf("parse UPDATE: op=%+v err=%v", upd, err)
	}
	if upd.Op != shared.RowOpUpdate || upd.Before["status"] != "pending" || upd.After["status"] != "paid" {
		t.Fatalf("unexpected UPDATE parsed: %+v", upd)
	}

	// DELETE on non-public schema.
	delLine := `table billing.invoices: DELETE: id[integer]:7 status[text]:'void'`
	del, err := pgcapture.ParseTestDecodingLine(delLine)
	if err != nil || del == nil {
		t.Fatalf("parse DELETE: op=%+v err=%v", del, err)
	}
	if del.Table != "billing.invoices" || del.Op != shared.RowOpDelete || del.Before["id"] != int64(7) {
		t.Fatalf("unexpected DELETE parsed: %+v", del)
	}
}

func TestStartChecksWalLevelAndWarnings(t *testing.T) {
	ctx := context.Background()

	// Rejects non-logical wal_level.
	bad := newFakeBackend()
	bad.walLevel = "replica"
	if _, err := pgcapture.StartWithBackend(ctx, bad, t.TempDir()); err == nil || !strings.Contains(err.Error(), "wal_level") {
		t.Fatalf("expected wal_level error, got %v", err)
	}

	// Accepts logical wal_level and reports warnings for no-PK and non-FULL replica identity.
	good := newFakeBackend()
	good.tables = []pgcapture.TableInfo{
		{Schema: "public", Name: "orders", PrimaryKeys: []string{"id"}, ReplicaIdentity: "f"},
		{Schema: "public", Name: "jobs", PrimaryKeys: []string{"id"}, ReplicaIdentity: "d"},
		{Schema: "public", Name: "audit_logs", PrimaryKeys: nil, ReplicaIdentity: "d"},
		{Schema: "public", Name: "schema_migrations", PrimaryKeys: []string{"version"}, ReplicaIdentity: "d"},
	}

	cap, err := pgcapture.StartWithBackend(ctx, good, t.TempDir())
	if err != nil {
		t.Fatalf("StartWithBackend: %v", err)
	}
	defer cap.Close()

	if !strings.HasPrefix(cap.SlotName(), "eden_") {
		t.Fatalf("expected slot name starting with eden_, got %q", cap.SlotName())
	}
	warnings := cap.Warnings()
	if len(warnings) != 2 {
		t.Fatalf("expected 2 warnings (jobs non-FULL, audit_logs no PK), got %v", warnings)
	}
}

func TestBoundarySinceAndTableFiltering(t *testing.T) {
	ctx := context.Background()
	fb := newFakeBackend()
	fb.tables = []pgcapture.TableInfo{
		{Schema: "public", Name: "orders", PrimaryKeys: []string{"id"}, ReplicaIdentity: "f"},
		{Schema: "public", Name: "jobs", PrimaryKeys: []string{"id"}, ReplicaIdentity: "f"},
		{Schema: "public", Name: "audit_logs", PrimaryKeys: nil, ReplicaIdentity: "d"},
		{Schema: "public", Name: "schema_migrations", PrimaryKeys: []string{"version"}, ReplicaIdentity: "f"},
	}

	cap, err := pgcapture.StartWithBackend(ctx, fb, t.TempDir())
	if err != nil {
		t.Fatalf("StartWithBackend: %v", err)
	}
	defer cap.Close()

	baseLSN, err := cap.Boundary(ctx)
	if err != nil || baseLSN != "0/16B3700" {
		t.Fatalf("Boundary = %q, err=%v", baseLSN, err)
	}

	// Add changes before, AT (exact pg_current_wal_lsn start!), and after baseLSN, plus ignored tables.
	fb.changes = []pgcapture.SlotChange{
		{LSN: "0/16B3600", Data: `table public.orders: INSERT: id[integer]:1 status[text]:'pending' total[integer]:4200`}, // older than baseLSN -> skipped
		{LSN: "0/16B3700", Data: `table public.jobs: INSERT: id[integer]:10 kind[text]:'welcome_email' status[text]:'queued'`}, // exact boundary LSN -> INCLUDED!
		{LSN: "0/16B3710", Data: `table public.schema_migrations: INSERT: version[text]:'004_retry'`}, // migration bookkeeping -> skipped
		{LSN: "0/16B3720", Data: `table public.audit_logs: INSERT: msg[text]:'no pk'`},               // no primary key -> skipped
		{LSN: "0/16B3740", Data: `table public.orders: UPDATE: old-key: id[integer]:1 status[text]:'pending' total[integer]:4200 new-tuple: id[integer]:1 status[text]:'paid' total[integer]:4200`},
		{LSN: "0/16B3748", Data: `COMMIT`},
	}
	fb.currentLSN = "0/16B3750"

	rows, nextLSN, err := cap.Since(ctx, baseLSN)
	if err != nil {
		t.Fatalf("Since(baseLSN): %v", err)
	}
	if nextLSN != "0/16B3750" {
		t.Fatalf("nextLSN = %q, want 0/16B3750", nextLSN)
	}
	if len(rows) != 2 {
		t.Fatalf("expected 2 captured rows (jobs insert + orders update), got %d: %+v", len(rows), rows)
	}

	if rows[0].Table != "jobs" || rows[0].Op != shared.RowOpInsert || !reflect.DeepEqual(rows[0].PK, map[string]any{"id": int64(10)}) {
		t.Fatalf("unexpected row[0]: %+v", rows[0])
	}
	if rows[1].Table != "orders" || rows[1].Op != shared.RowOpUpdate || rows[1].Before["status"] != "pending" || rows[1].After["status"] != "paid" {
		t.Fatalf("unexpected row[1]: %+v", rows[1])
	}

	// Reading again from nextLSN returns no duplicate rows.
	more, lsn2, err := cap.Since(ctx, nextLSN)
	if err != nil {
		t.Fatalf("Since(nextLSN): %v", err)
	}
	if len(more) != 0 || lsn2 != nextLSN {
		t.Fatalf("expected 0 rows on second read, got rows=%+v lsn=%q", more, lsn2)
	}

	// Advance records slot advancement cleanly.
	if err := cap.Advance(ctx, nextLSN); err != nil {
		t.Fatalf("Advance: %v", err)
	}
	if fb.advancedTo != nextLSN {
		t.Fatalf("expected slot advanced to %q, got %q", nextLSN, fb.advancedTo)
	}
}

func TestResetForForkCreatesNewSlot(t *testing.T) {
	ctx := context.Background()
	stateDir := t.TempDir()
	fb := newFakeBackend()

	cap, err := pgcapture.StartWithBackend(ctx, fb, stateDir)
	if err != nil {
		t.Fatalf("StartWithBackend: %v", err)
	}
	parentSlot := cap.SlotName()

	// Reopening with the same stateDir reuses the existing slot.
	cap2, err := pgcapture.StartWithBackend(ctx, fb, stateDir)
	if err != nil {
		t.Fatalf("StartWithBackend reopen: %v", err)
	}
	if cap2.SlotName() != parentSlot {
		t.Fatalf("expected reused slot %q, got %q", parentSlot, cap2.SlotName())
	}

	// Forking creates a distinct slot and saves it to stateDir/pgcapture.json.
	if _, err := cap2.ResetForFork(ctx); err != nil {
		t.Fatalf("ResetForFork: %v", err)
	}
	forkSlot := cap2.SlotName()
	if forkSlot == parentSlot {
		t.Fatalf("fork slot should differ from parent slot %q", parentSlot)
	}
	if !fb.slots[forkSlot] {
		t.Fatalf("fork slot %q was not created on backend", forkSlot)
	}
	if _, err := os.Stat(filepath.Join(stateDir, "pgcapture.json")); err != nil {
		t.Fatalf("expected pgcapture.json state file: %v", err)
	}
}

func TestLivePostgresOptional(t *testing.T) {
	dsn := os.Getenv("EDEN_TEST_PG_DSN")
	if dsn == "" {
		t.Skip("set EDEN_TEST_PG_DSN to run live Postgres logical decoding test")
	}
	ctx := context.Background()
	cap, err := pgcapture.Start(ctx, dsn, t.TempDir())
	if err != nil {
		t.Fatalf("pgcapture.Start: %v", err)
	}
	defer cap.Close()

	lsn, err := cap.Boundary(ctx)
	if err != nil || lsn == "" {
		t.Fatalf("Boundary: lsn=%q err=%v", lsn, err)
	}
	if _, _, err := cap.Since(ctx, lsn); err != nil {
		t.Fatalf("Since: %v", err)
	}
}
