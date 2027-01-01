package pgcapture

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/jackc/pgx/v5"

	"github.com/cridiv/Eden/shared"
)

const stateFilename = "pgcapture.json"

// TableInfo holds schema metadata needed to capture rows from one Postgres table.
type TableInfo struct {
	Schema          string
	Name            string
	PrimaryKeys     []string
	ReplicaIdentity string // "f" (full), "d" (default), "n" (nothing), "i" (index)
}

// SlotChange represents one raw row returned by pg_logical_slot_peek_changes.
type SlotChange struct {
	LSN  string
	Data string
}

// Backend abstracts the Postgres SQL operations used by Capture so unit tests can run without a live server.
type Backend interface {
	WALLevel(ctx context.Context) (string, error)
	TableMetadata(ctx context.Context) ([]TableInfo, error)
	SlotExists(ctx context.Context, slotName string) (bool, error)
	CreateLogicalSlot(ctx context.Context, slotName string) (string, error)
	CurrentLSN(ctx context.Context) (string, error)
	PeekChanges(ctx context.Context, slotName string) ([]SlotChange, error)
	AdvanceSlot(ctx context.Context, slotName, uptoLSN string) error
	Close(ctx context.Context) error
}

type captureState struct {
	SlotName string `json:"slotName"`
}

// Capture tracks Postgres row changes via logical decoding for a single tracked machine.
// It implements the G8 contract imported by virtax-sessiond: Start, Boundary, Since, Close.
type Capture struct {
	mu          sync.Mutex
	backend     Backend
	stateDir    string
	slotName    string
	primaryKeys map[string][]string
	warnings    []string
}

// Start connects to Postgres at dsn, checks wal_level=logical and table primary keys,
// ensures a logical replication slot exists, and returns a Capture ready for Boundary/Since calls.
func Start(ctx context.Context, dsn, dir string) (*Capture, error) {
	if strings.TrimSpace(dsn) == "" {
		return nil, errors.New("pgcapture: postgres DSN is required")
	}
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		return nil, fmt.Errorf("pgcapture: connect postgres: %w", err)
	}
	cap, err := StartWithBackend(ctx, &pgxBackend{conn: conn}, dir)
	if err != nil {
		_ = conn.Close(ctx)
		return nil, err
	}
	return cap, nil
}

// StartWithBackend initializes a Capture using a provided Backend (used in unit tests).
func StartWithBackend(ctx context.Context, backend Backend, dir string) (*Capture, error) {
	if backend == nil {
		return nil, errors.New("pgcapture: backend is required")
	}
	if dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, fmt.Errorf("pgcapture: create state dir: %w", err)
		}
	}

	walLevel, err := backend.WALLevel(ctx)
	if err != nil {
		return nil, fmt.Errorf("pgcapture: check wal_level: %w", err)
	}
	if !strings.EqualFold(strings.TrimSpace(walLevel), "logical") {
		return nil, fmt.Errorf("pgcapture: postgres wal_level is %q, expected \"logical\" (set wal_level=logical and restart Postgres)", walLevel)
	}

	c := &Capture{
		backend:     backend,
		stateDir:    dir,
		primaryKeys: make(map[string][]string),
	}

	if err := c.refreshMetadataLocked(ctx); err != nil {
		return nil, err
	}

	slotName, err := c.loadOrCreateSlotLocked(ctx)
	if err != nil {
		return nil, err
	}
	c.slotName = slotName

	return c, nil
}

// Boundary returns Postgres's current WAL position (LSN).
// It does minimal work (< 1 ms) so virtax-sessiond can call it safely inside Virtax's 5 s before-capture hook.
func (c *Capture) Boundary(ctx context.Context) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	lsn, err := c.backend.CurrentLSN(ctx)
	if err != nil {
		return "", fmt.Errorf("pgcapture: read current LSN: %w", err)
	}
	return strings.TrimSpace(lsn), nil
}

// Since reads all logical decoding row changes strictly after sinceLSN (or all pending changes if sinceLSN is empty)
// and returns the parsed shared.RowChange slice along with the new high-water LSN.
func (c *Capture) Since(ctx context.Context, sinceLSN string) ([]shared.RowChange, string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	var sinceVal uint64
	if strings.TrimSpace(sinceLSN) != "" {
		v, err := ParseLSN(sinceLSN)
		if err != nil {
			return nil, "", fmt.Errorf("pgcapture: invalid sinceLSN: %w", err)
		}
		sinceVal = v
	}

	// Refresh table metadata so tables created by recent migrations have their PKs loaded.
	if err := c.refreshMetadataLocked(ctx); err != nil {
		return nil, "", err
	}

	rawChanges, err := c.backend.PeekChanges(ctx, c.slotName)
	if err != nil {
		return nil, "", fmt.Errorf("pgcapture: peek slot %s: %w", c.slotName, err)
	}

	rows := []shared.RowChange{}
	maxVal := sinceVal
	sawChange := false

	for _, ch := range rawChanges {
		chVal, err := ParseLSN(ch.LSN)
		if err != nil {
			return nil, "", fmt.Errorf("pgcapture: invalid change LSN %q: %w", ch.LSN, err)
		}
		if sinceVal > 0 && chVal < sinceVal {
			continue
		}
		if chVal >= maxVal {
			maxVal = chVal
			sawChange = true
		}

		decoded, err := ParseTestDecodingLine(ch.Data)
		if err != nil {
			return nil, "", err
		}
		if decoded == nil {
			continue
		}

		pkCols := c.primaryKeys[decoded.Table]
		rc, keep, err := BuildRowChange(decoded, pkCols)
		if err != nil {
			return nil, "", err
		}
		if keep {
			rows = append(rows, rc)
		}
	}

	cur, err := c.backend.CurrentLSN(ctx)
	if err != nil {
		return nil, "", fmt.Errorf("pgcapture: read current LSN: %w", err)
	}
	nextLSN := strings.TrimSpace(cur)
	if curVal, err := ParseLSN(nextLSN); err == nil {
		if sawChange && curVal <= maxVal {
			nextLSN = formatLSN(maxVal + 1)
		} else if !sawChange && sinceVal > 0 && curVal < sinceVal {
			nextLSN = strings.TrimSpace(sinceLSN)
		}
	}

	return rows, nextLSN, nil
}

// Advance moves the replication slot forward to uptoLSN once changes have been safely sealed.
func (c *Capture) Advance(ctx context.Context, uptoLSN string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, err := ParseLSN(uptoLSN); err != nil {
		return fmt.Errorf("pgcapture: invalid advance LSN: %w", err)
	}
	if err := c.backend.AdvanceSlot(ctx, c.slotName, uptoLSN); err != nil {
		return fmt.Errorf("pgcapture: advance slot %s: %w", c.slotName, err)
	}
	return nil
}

// ResetForFork creates a brand-new logical replication slot for a newly forked VM
// (called on after-start-from-point) so the fork and parent do not share or consume each other's slot.
func (c *Capture) ResetForFork(ctx context.Context) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	newSlot, err := generateSlotName()
	if err != nil {
		return "", err
	}
	lsn, err := c.backend.CreateLogicalSlot(ctx, newSlot)
	if err != nil {
		return "", fmt.Errorf("pgcapture: create fork slot %s: %w", newSlot, err)
	}
	c.slotName = newSlot
	if err := c.saveStateLocked(); err != nil {
		return "", err
	}
	return strings.TrimSpace(lsn), nil
}

// SlotName returns the active Postgres logical replication slot name.
func (c *Capture) SlotName() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.slotName
}

// Warnings returns diagnostic warnings discovered during startup/metadata refresh
// (such as tables without primary keys or tables without REPLICA IDENTITY FULL).
func (c *Capture) Warnings() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.warnings)
}

// Close closes the underlying Postgres connection.
func (c *Capture) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.backend == nil {
		return nil
	}
	return c.backend.Close(context.Background())
}

func (c *Capture) refreshMetadataLocked(ctx context.Context) error {
	tables, err := c.backend.TableMetadata(ctx)
	if err != nil {
		return fmt.Errorf("pgcapture: read table metadata: %w", err)
	}

	pks := make(map[string][]string, len(tables))
	var warnings []string

	for _, tbl := range tables {
		if IsIgnoredTable(tbl.Schema, tbl.Name) {
			continue
		}
		norm := NormalizeTableName(tbl.Schema, tbl.Name)
		if len(tbl.PrimaryKeys) == 0 {
			warnings = append(warnings, fmt.Sprintf("table %s has no primary key and will be skipped from row capture", norm))
			continue
		}
		pks[norm] = slices.Clone(tbl.PrimaryKeys)
		if tbl.ReplicaIdentity != "" && tbl.ReplicaIdentity != "f" {
			warnings = append(warnings, fmt.Sprintf("table %s has replica identity %q (set REPLICA IDENTITY FULL to capture old row values)", norm, tbl.ReplicaIdentity))
		}
	}

	c.primaryKeys = pks
	c.warnings = warnings
	return nil
}

func (c *Capture) loadOrCreateSlotLocked(ctx context.Context) (string, error) {
	if st, err := c.loadStateLocked(); err == nil && st.SlotName != "" {
		exists, err := c.backend.SlotExists(ctx, st.SlotName)
		if err != nil {
			return "", fmt.Errorf("pgcapture: check slot %s: %w", st.SlotName, err)
		}
		if exists {
			return st.SlotName, nil
		}
	}

	slotName, err := generateSlotName()
	if err != nil {
		return "", err
	}
	if _, err := c.backend.CreateLogicalSlot(ctx, slotName); err != nil {
		return "", fmt.Errorf("pgcapture: create slot %s: %w", slotName, err)
	}
	c.slotName = slotName
	if err := c.saveStateLocked(); err != nil {
		return "", err
	}
	return slotName, nil
}

func (c *Capture) statePath() string {
	if c.stateDir == "" {
		return ""
	}
	return filepath.Join(c.stateDir, stateFilename)
}

func (c *Capture) loadStateLocked() (captureState, error) {
	p := c.statePath()
	if p == "" {
		return captureState{}, os.ErrNotExist
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return captureState{}, err
	}
	var st captureState
	if err := json.Unmarshal(b, &st); err != nil {
		return captureState{}, err
	}
	return st, nil
}

func (c *Capture) saveStateLocked() error {
	p := c.statePath()
	if p == "" {
		return nil
	}
	b, err := json.MarshalIndent(captureState{SlotName: c.slotName}, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(p, b, 0o600)
}

func generateSlotName() (string, error) {
	buf := make([]byte, 6)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("pgcapture: generate slot name: %w", err)
	}
	return "eden_" + hex.EncodeToString(buf), nil
}

// --- Real Postgres backend powered by github.com/jackc/pgx/v5 ---

type pgxBackend struct {
	conn *pgx.Conn
}

func (b *pgxBackend) WALLevel(ctx context.Context) (string, error) {
	var level string
	if err := b.conn.QueryRow(ctx, "SHOW wal_level").Scan(&level); err != nil {
		return "", err
	}
	return level, nil
}

func (b *pgxBackend) TableMetadata(ctx context.Context) ([]TableInfo, error) {
	rows, err := b.conn.Query(ctx, `
		SELECT
			n.nspname AS schema_name,
			c.relname AS table_name,
			c.relreplident::text AS replica_identity,
			COALESCE(
				(
					SELECT array_agg(a.attname ORDER BY ord.n)
					FROM pg_index i
					JOIN LATERAL unnest(i.indkey) WITH ORDINALITY AS ord(attnum, n) ON TRUE
					JOIN pg_attribute a ON a.attrelid = i.indrelid AND a.attnum = ord.attnum
					WHERE i.indrelid = c.oid AND i.indisprimary
				),
				ARRAY[]::text[]
			) AS pk_cols
		FROM pg_class c
		JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE c.relkind IN ('r', 'p')
		  AND n.nspname NOT IN ('pg_catalog', 'information_schema', 'pg_toast')
		ORDER BY n.nspname, c.relname
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []TableInfo
	for rows.Next() {
		var info TableInfo
		if err := rows.Scan(&info.Schema, &info.Name, &info.ReplicaIdentity, &info.PrimaryKeys); err != nil {
			return nil, err
		}
		out = append(out, info)
	}
	return out, rows.Err()
}

func (b *pgxBackend) SlotExists(ctx context.Context, slotName string) (bool, error) {
	var exists bool
	err := b.conn.QueryRow(ctx, `
		SELECT EXISTS(SELECT 1 FROM pg_replication_slots WHERE slot_name = $1)
	`, slotName).Scan(&exists)
	return exists, err
}

func (b *pgxBackend) CreateLogicalSlot(ctx context.Context, slotName string) (string, error) {
	var lsn string
	err := b.conn.QueryRow(ctx, `
		SELECT lsn::text FROM pg_create_logical_replication_slot($1, 'test_decoding')
	`, slotName).Scan(&lsn)
	return lsn, err
}

func (b *pgxBackend) CurrentLSN(ctx context.Context) (string, error) {
	var lsn string
	err := b.conn.QueryRow(ctx, `SELECT pg_current_wal_lsn()::text`).Scan(&lsn)
	return lsn, err
}

func (b *pgxBackend) PeekChanges(ctx context.Context, slotName string) ([]SlotChange, error) {
	rows, err := b.conn.Query(ctx, `
		SELECT lsn::text, data
		FROM pg_logical_slot_peek_changes($1, NULL, NULL, 'include-xids', '0', 'include-timestamp', '0')
	`, slotName)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []SlotChange
	for rows.Next() {
		var ch SlotChange
		if err := rows.Scan(&ch.LSN, &ch.Data); err != nil {
			return nil, err
		}
		out = append(out, ch)
	}
	return out, rows.Err()
}

func (b *pgxBackend) AdvanceSlot(ctx context.Context, slotName, uptoLSN string) error {
	_, err := b.conn.Exec(ctx, `
		SELECT pg_replication_slot_advance($1, $2::pg_lsn)
	`, slotName, uptoLSN)
	return err
}

func (b *pgxBackend) Close(ctx context.Context) error {
	return b.conn.Close(ctx)
}
