package history

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"

	"github.com/cridiv/Eden/shared"
)

// ErrNotFound is returned when a requested record does not exist in the history database.
var ErrNotFound = errors.New("not found")

// Machine represents a tracked VM and the checkpoint it forked from (if any).
type Machine struct {
	ID                 string
	ParentCheckpointID *string
	CreatedAt          time.Time
}

// BlobMeta records metadata for a content-addressed file blob stored on disk.
type BlobMeta struct {
	SHA256    string
	Size      int64
	CreatedAt time.Time
}

// Event represents an entry in the append-only live history feed.
type Event struct {
	Seq       int64
	MachineID string
	Type      string
	Payload   json.RawMessage
	CreatedAt time.Time
}

// DB wraps the SQLite connection backing the history service.
type DB struct {
	sql  *sql.DB
	path string
}

const schemaSQL = `
CREATE TABLE IF NOT EXISTS machines (
	id TEXT PRIMARY KEY,
	parent_checkpoint_id TEXT,
	created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS commits (
	id TEXT PRIMARY KEY,
	machine_id TEXT NOT NULL REFERENCES machines(id),
	parent_id TEXT,
	actor TEXT NOT NULL,
	why TEXT NOT NULL,
	ran TEXT NOT NULL DEFAULT '',
	changes_json TEXT NOT NULL,
	tests TEXT NOT NULL,
	created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS checkpoints (
	id TEXT PRIMARY KEY,
	commit_id TEXT NOT NULL REFERENCES commits(id),
	machine_id TEXT NOT NULL REFERENCES machines(id),
	point_id TEXT NOT NULL,
	parent_checkpoint_id TEXT,
	complete INTEGER NOT NULL DEFAULT 0,
	created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS blobs (
	sha256 TEXT PRIMARY KEY,
	size INTEGER NOT NULL,
	created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS events (
	seq INTEGER PRIMARY KEY AUTOINCREMENT,
	machine_id TEXT NOT NULL,
	type TEXT NOT NULL,
	payload_json TEXT NOT NULL,
	created_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_commits_machine_id ON commits(machine_id);
CREATE INDEX IF NOT EXISTS idx_commits_parent_id ON commits(parent_id);
CREATE INDEX IF NOT EXISTS idx_checkpoints_machine_id ON checkpoints(machine_id);
CREATE INDEX IF NOT EXISTS idx_events_machine_id ON events(machine_id);
`

// OpenDB opens (or creates) the SQLite database at path, applies pragmas, and initializes the schema.
func OpenDB(path string) (*DB, error) {
	if path == "" {
		return nil, errors.New("database path is required")
	}
	if path != ":memory:" && !strings.HasPrefix(path, "file::memory:") {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return nil, fmt.Errorf("create db directory: %w", err)
		}
	}

	sqlDB, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("open sqlite db: %w", err)
	}
	sqlDB.SetMaxOpenConns(1)

	pragmas := []string{
		"PRAGMA journal_mode = WAL;",
		"PRAGMA foreign_keys = ON;",
		"PRAGMA busy_timeout = 5000;",
	}
	for _, p := range pragmas {
		if _, err := sqlDB.Exec(p); err != nil {
			_ = sqlDB.Close()
			return nil, fmt.Errorf("apply %q: %w", p, err)
		}
	}

	if _, err := sqlDB.Exec(schemaSQL); err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("initialize schema: %w", err)
	}

	return &DB{sql: sqlDB, path: path}, nil
}

// Close closes the underlying SQLite database connection.
func (d *DB) Close() error {
	return d.sql.Close()
}

// Ping verifies that the database connection is alive.
func (d *DB) Ping(ctx context.Context) error {
	return d.sql.PingContext(ctx)
}

// JournalMode returns the active SQLite journal_mode pragma value.
func (d *DB) JournalMode(ctx context.Context) (string, error) {
	var mode string
	if err := d.sql.QueryRowContext(ctx, "PRAGMA journal_mode;").Scan(&mode); err != nil {
		return "", fmt.Errorf("query journal_mode: %w", err)
	}
	return mode, nil
}

// RecordMachine inserts a machine record or updates its parent checkpoint if not already set.
func (d *DB) RecordMachine(ctx context.Context, m Machine) error {
	if m.ID == "" {
		return errors.New("machine id is required")
	}
	createdAt := m.CreatedAt
	if createdAt.IsZero() {
		createdAt = time.Now().UTC()
	}

	_, err := d.sql.ExecContext(ctx, `
		INSERT INTO machines (id, parent_checkpoint_id, created_at)
		VALUES (?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			parent_checkpoint_id = COALESCE(excluded.parent_checkpoint_id, machines.parent_checkpoint_id)
	`, m.ID, nullString(m.ParentCheckpointID), formatTime(createdAt))
	if err != nil {
		return fmt.Errorf("record machine %s: %w", m.ID, err)
	}
	return nil
}

// GetMachine fetches a machine record by ID.
func (d *DB) GetMachine(ctx context.Context, id string) (Machine, error) {
	var (
		m         Machine
		parentCP  sql.NullString
		createdAt string
	)
	err := d.sql.QueryRowContext(ctx, `
		SELECT id, parent_checkpoint_id, created_at
		FROM machines
		WHERE id = ?
	`, id).Scan(&m.ID, &parentCP, &createdAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Machine{}, ErrNotFound
	}
	if err != nil {
		return Machine{}, fmt.Errorf("get machine %s: %w", id, err)
	}
	m.ParentCheckpointID = stringPtr(parentCP)
	t, err := parseTime(createdAt)
	if err != nil {
		return Machine{}, fmt.Errorf("parse machine %s created_at: %w", id, err)
	}
	m.CreatedAt = t
	return m, nil
}

// SaveCommit validates and persists a commit, auto-registering its machine record if needed.
func (d *DB) SaveCommit(ctx context.Context, c shared.Commit) error {
	if err := c.Validate(); err != nil {
		return fmt.Errorf("invalid commit: %w", err)
	}
	changesJSON, err := json.Marshal(c.Changes)
	if err != nil {
		return fmt.Errorf("marshal commit %s changes: %w", c.ID, err)
	}

	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, `
		INSERT OR IGNORE INTO machines (id, parent_checkpoint_id, created_at)
		VALUES (?, NULL, ?)
	`, c.MachineID, formatTime(c.CreatedAt)); err != nil {
		return fmt.Errorf("ensure machine %s: %w", c.MachineID, err)
	}

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO commits (id, machine_id, parent_id, actor, why, ran, changes_json, tests, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, c.ID, c.MachineID, nullString(c.Parent), c.Actor, c.Why, c.Ran, string(changesJSON), string(c.Tests), formatTime(c.CreatedAt)); err != nil {
		return fmt.Errorf("insert commit %s: %w", c.ID, err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit tx: %w", err)
	}
	return nil
}

// GetCommit fetches a commit by ID.
func (d *DB) GetCommit(ctx context.Context, id string) (shared.Commit, error) {
	row := d.sql.QueryRowContext(ctx, `
		SELECT id, machine_id, parent_id, actor, why, ran, changes_json, tests, created_at
		FROM commits
		WHERE id = ?
	`, id)
	c, err := scanCommit(row)
	if errors.Is(err, sql.ErrNoRows) {
		return shared.Commit{}, ErrNotFound
	}
	if err != nil {
		return shared.Commit{}, fmt.Errorf("get commit %s: %w", id, err)
	}
	return c, nil
}

// ListCommitsByMachine returns all commits belonging to a machine ordered chronologically.
func (d *DB) ListCommitsByMachine(ctx context.Context, machineID string) ([]shared.Commit, error) {
	rows, err := d.sql.QueryContext(ctx, `
		SELECT id, machine_id, parent_id, actor, why, ran, changes_json, tests, created_at
		FROM commits
		WHERE machine_id = ?
		ORDER BY created_at ASC, id ASC
	`, machineID)
	if err != nil {
		return nil, fmt.Errorf("list commits for %s: %w", machineID, err)
	}
	defer rows.Close()

	var commits []shared.Commit
	for rows.Next() {
		c, err := scanCommit(rows)
		if err != nil {
			return nil, fmt.Errorf("scan commit for %s: %w", machineID, err)
		}
		commits = append(commits, c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate commits for %s: %w", machineID, err)
	}
	return commits, nil
}

// SaveCheckpoint validates and persists a checkpoint record.
func (d *DB) SaveCheckpoint(ctx context.Context, cp shared.Checkpoint) error {
	if err := cp.Validate(); err != nil {
		return fmt.Errorf("invalid checkpoint: %w", err)
	}
	complete := 0
	if cp.Complete {
		complete = 1
	}
	_, err := d.sql.ExecContext(ctx, `
		INSERT INTO checkpoints (id, commit_id, machine_id, point_id, parent_checkpoint_id, complete, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)
	`, cp.ID, cp.CommitID, cp.MachineID, cp.PointID, nullString(cp.ParentCheckpointID), complete, formatTime(cp.CreatedAt))
	if err != nil {
		return fmt.Errorf("insert checkpoint %s: %w", cp.ID, err)
	}
	return nil
}

// GetCheckpoint fetches a checkpoint by ID.
func (d *DB) GetCheckpoint(ctx context.Context, id string) (shared.Checkpoint, error) {
	row := d.sql.QueryRowContext(ctx, `
		SELECT id, commit_id, machine_id, point_id, parent_checkpoint_id, complete, created_at
		FROM checkpoints
		WHERE id = ?
	`, id)
	cp, err := scanCheckpoint(row)
	if errors.Is(err, sql.ErrNoRows) {
		return shared.Checkpoint{}, ErrNotFound
	}
	if err != nil {
		return shared.Checkpoint{}, fmt.Errorf("get checkpoint %s: %w", id, err)
	}
	return cp, nil
}

// ListCheckpointsByMachine returns all checkpoints belonging to a machine ordered chronologically.
func (d *DB) ListCheckpointsByMachine(ctx context.Context, machineID string) ([]shared.Checkpoint, error) {
	rows, err := d.sql.QueryContext(ctx, `
		SELECT id, commit_id, machine_id, point_id, parent_checkpoint_id, complete, created_at
		FROM checkpoints
		WHERE machine_id = ?
		ORDER BY created_at ASC, id ASC
	`, machineID)
	if err != nil {
		return nil, fmt.Errorf("list checkpoints for %s: %w", machineID, err)
	}
	defer rows.Close()

	var cps []shared.Checkpoint
	for rows.Next() {
		cp, err := scanCheckpoint(rows)
		if err != nil {
			return nil, fmt.Errorf("scan checkpoint for %s: %w", machineID, err)
		}
		cps = append(cps, cp)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate checkpoints for %s: %w", machineID, err)
	}
	return cps, nil
}

// LatestCheckpointByMachine returns the most recent checkpoint for a machine.
func (d *DB) LatestCheckpointByMachine(ctx context.Context, machineID string) (shared.Checkpoint, error) {
	row := d.sql.QueryRowContext(ctx, `
		SELECT id, commit_id, machine_id, point_id, parent_checkpoint_id, complete, created_at
		FROM checkpoints
		WHERE machine_id = ?
		ORDER BY created_at DESC, rowid DESC
		LIMIT 1
	`, machineID)
	cp, err := scanCheckpoint(row)
	if errors.Is(err, sql.ErrNoRows) {
		return shared.Checkpoint{}, ErrNotFound
	}
	if err != nil {
		return shared.Checkpoint{}, fmt.Errorf("latest checkpoint for %s: %w", machineID, err)
	}
	return cp, nil
}

// LatestCompleteCheckpointByMachine returns the most recent complete checkpoint for a machine.
func (d *DB) LatestCompleteCheckpointByMachine(ctx context.Context, machineID string) (shared.Checkpoint, error) {
	row := d.sql.QueryRowContext(ctx, `
		SELECT id, commit_id, machine_id, point_id, parent_checkpoint_id, complete, created_at
		FROM checkpoints
		WHERE machine_id = ? AND complete = 1
		ORDER BY created_at DESC, rowid DESC
		LIMIT 1
	`, machineID)
	cp, err := scanCheckpoint(row)
	if errors.Is(err, sql.ErrNoRows) {
		return shared.Checkpoint{}, ErrNotFound
	}
	if err != nil {
		return shared.Checkpoint{}, fmt.Errorf("latest complete checkpoint for %s: %w", machineID, err)
	}
	return cp, nil
}

// SaveBlobMeta idempotently records metadata for a stored blob.
func (d *DB) SaveBlobMeta(ctx context.Context, meta BlobMeta) error {
	if meta.SHA256 == "" {
		return errors.New("blob sha256 is required")
	}
	if meta.Size < 0 {
		return errors.New("blob size cannot be negative")
	}
	createdAt := meta.CreatedAt
	if createdAt.IsZero() {
		createdAt = time.Now().UTC()
	}

	_, err := d.sql.ExecContext(ctx, `
		INSERT OR IGNORE INTO blobs (sha256, size, created_at)
		VALUES (?, ?, ?)
	`, meta.SHA256, meta.Size, formatTime(createdAt))
	if err != nil {
		return fmt.Errorf("save blob meta %s: %w", meta.SHA256, err)
	}
	return nil
}

// GetBlobMeta fetches blob metadata by SHA-256 digest.
func (d *DB) GetBlobMeta(ctx context.Context, sha256 string) (BlobMeta, error) {
	var (
		meta      BlobMeta
		createdAt string
	)
	err := d.sql.QueryRowContext(ctx, `
		SELECT sha256, size, created_at
		FROM blobs
		WHERE sha256 = ?
	`, sha256).Scan(&meta.SHA256, &meta.Size, &createdAt)
	if errors.Is(err, sql.ErrNoRows) {
		return BlobMeta{}, ErrNotFound
	}
	if err != nil {
		return BlobMeta{}, fmt.Errorf("get blob meta %s: %w", sha256, err)
	}
	t, err := parseTime(createdAt)
	if err != nil {
		return BlobMeta{}, fmt.Errorf("parse blob %s created_at: %w", sha256, err)
	}
	meta.CreatedAt = t
	return meta, nil
}

// HasBlobMeta reports whether blob metadata for sha256 exists.
func (d *DB) HasBlobMeta(ctx context.Context, sha256 string) (bool, error) {
	var exists int
	err := d.sql.QueryRowContext(ctx, `
		SELECT 1 FROM blobs WHERE sha256 = ? LIMIT 1
	`, sha256).Scan(&exists)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("check blob meta %s: %w", sha256, err)
	}
	return true, nil
}

// AppendEvent appends a new event to the live history feed and returns its sequence number.
func (d *DB) AppendEvent(ctx context.Context, machineID, eventType string, payload any) (int64, error) {
	if machineID == "" {
		return 0, errors.New("event machineID is required")
	}
	if eventType == "" {
		return 0, errors.New("event type is required")
	}

	payloadBytes := []byte("{}")
	if payload != nil {
		b, err := json.Marshal(payload)
		if err != nil {
			return 0, fmt.Errorf("marshal event payload: %w", err)
		}
		payloadBytes = b
	}

	res, err := d.sql.ExecContext(ctx, `
		INSERT INTO events (machine_id, type, payload_json, created_at)
		VALUES (?, ?, ?, ?)
	`, machineID, eventType, string(payloadBytes), formatTime(time.Now().UTC()))
	if err != nil {
		return 0, fmt.Errorf("append event: %w", err)
	}
	seq, err := res.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("read event seq: %w", err)
	}
	return seq, nil
}

// ListEvents returns up to limit events with seq > afterSeq ordered by ascending seq.
func (d *DB) ListEvents(ctx context.Context, afterSeq int64, limit int) ([]Event, error) {
	if limit <= 0 {
		limit = 100
	}
	rows, err := d.sql.QueryContext(ctx, `
		SELECT seq, machine_id, type, payload_json, created_at
		FROM events
		WHERE seq > ?
		ORDER BY seq ASC
		LIMIT ?
	`, afterSeq, limit)
	if err != nil {
		return nil, fmt.Errorf("list events: %w", err)
	}
	defer rows.Close()

	var events []Event
	for rows.Next() {
		var (
			ev          Event
			payloadJSON string
			createdAt   string
		)
		if err := rows.Scan(&ev.Seq, &ev.MachineID, &ev.Type, &payloadJSON, &createdAt); err != nil {
			return nil, fmt.Errorf("scan event: %w", err)
		}
		ev.Payload = json.RawMessage(payloadJSON)
		t, err := parseTime(createdAt)
		if err != nil {
			return nil, fmt.Errorf("parse event %d created_at: %w", ev.Seq, err)
		}
		ev.CreatedAt = t
		events = append(events, ev)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate events: %w", err)
	}
	return events, nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanCommit(s rowScanner) (shared.Commit, error) {
	var (
		c           shared.Commit
		parentID    sql.NullString
		changesJSON string
		tests       string
		createdAt   string
	)
	if err := s.Scan(&c.ID, &c.MachineID, &parentID, &c.Actor, &c.Why, &c.Ran, &changesJSON, &tests, &createdAt); err != nil {
		return shared.Commit{}, err
	}
	c.Parent = stringPtr(parentID)
	c.Tests = shared.TestStatus(tests)
	if err := json.Unmarshal([]byte(changesJSON), &c.Changes); err != nil {
		return shared.Commit{}, fmt.Errorf("unmarshal commit %s changes: %w", c.ID, err)
	}
	t, err := parseTime(createdAt)
	if err != nil {
		return shared.Commit{}, fmt.Errorf("parse commit %s created_at: %w", c.ID, err)
	}
	c.CreatedAt = t
	return c, nil
}

func scanCheckpoint(s rowScanner) (shared.Checkpoint, error) {
	var (
		cp        shared.Checkpoint
		parentCP  sql.NullString
		complete  int
		createdAt string
	)
	if err := s.Scan(&cp.ID, &cp.CommitID, &cp.MachineID, &cp.PointID, &parentCP, &complete, &createdAt); err != nil {
		return shared.Checkpoint{}, err
	}
	cp.ParentCheckpointID = stringPtr(parentCP)
	cp.Complete = complete != 0
	t, err := parseTime(createdAt)
	if err != nil {
		return shared.Checkpoint{}, fmt.Errorf("parse checkpoint %s created_at: %w", cp.ID, err)
	}
	cp.CreatedAt = t
	return cp, nil
}

func formatTime(t time.Time) string {
	return t.UTC().Format(time.RFC3339Nano)
}

func parseTime(s string) (time.Time, error) {
	return time.Parse(time.RFC3339Nano, s)
}

func nullString(p *string) sql.NullString {
	if p == nil {
		return sql.NullString{}
	}
	return sql.NullString{String: *p, Valid: true}
}

func stringPtr(ns sql.NullString) *string {
	if !ns.Valid {
		return nil
	}
	v := ns.String
	return &v
}
