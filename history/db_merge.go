package history

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/cridiv/Eden/shared"
)

// SQLDialect controls placeholder syntax for generated parameterized SQL statements.
type SQLDialect int

const (
	// DialectPostgres uses positional $1, $2, ... placeholders.
	DialectPostgres SQLDialect = iota
	// DialectQuestionMark uses ? placeholders (for database/sql SQLite tests).
	DialectQuestionMark
)

// ParameterizedSQL holds a SQL statement and its ordered bind arguments.
// Values are never interpolated into Query.
type ParameterizedSQL struct {
	Query string
	Args  []any
}

// MigrationScript pairs migration metadata with its SQL script content.
type MigrationScript struct {
	Meta shared.MigrationChange
	SQL  string
}

// SQLTx is a minimal transaction interface implemented by both pgx.Tx and *sql.Tx.
type SQLTx interface {
	Exec(ctx context.Context, query string, args ...any) error
	Commit(ctx context.Context) error
	Rollback(ctx context.Context) error
}

// SQLRunner opens transactions and declares the dialect used for parameterized SQL.
type SQLRunner interface {
	Begin(ctx context.Context) (SQLTx, error)
	Dialect() SQLDialect
}

// OrderMigrations merges migrations from fork A and fork B deterministically.
// Identical hashes are deduplicated; conflicting hashes for the same path or numeric prefix
// are returned as shared.ConflictMigration entries and excluded from the ordered output.
func OrderMigrations(migA, migB []shared.MigrationChange) ([]shared.MigrationChange, []shared.Conflict) {
	byPath := make(map[string]shared.MigrationChange)
	conflicts := []shared.Conflict{}
	conflictedPaths := make(map[string]bool)

	add := func(m shared.MigrationChange) {
		if prev, ok := byPath[m.Path]; ok {
			if prev.Hash == m.Hash {
				return
			}
			conflictedPaths[m.Path] = true
			conflicts = append(conflicts, newConflict(
				shared.ConflictMigration,
				m.Path,
				nil,
				prev.Hash,
				m.Hash,
				"",
			))
			return
		}
		byPath[m.Path] = m
	}

	for _, m := range migA {
		add(m)
	}
	for _, m := range migB {
		add(m)
	}

	// Group surviving migrations by their prefix/order key to catch two different files claiming
	// the same migration slot (e.g. 004_retry.sql vs 004_emails.sql) with different contents.
	bySlot := make(map[string][]shared.MigrationChange)
	for path, m := range byPath {
		if conflictedPaths[path] {
			continue
		}
		slot := migrationSlotKey(m)
		bySlot[slot] = append(bySlot[slot], m)
	}

	for _, slot := range slices.Sorted(maps.Keys(bySlot)) {
		group := bySlot[slot]
		if len(group) < 2 {
			continue
		}
		sort.Slice(group, func(i, j int) bool { return group[i].Path < group[j].Path })
		allSame := true
		for i := 1; i < len(group); i++ {
			if group[i].Hash != group[0].Hash {
				allSame = false
				break
			}
		}
		if !allSame {
			for _, m := range group {
				conflictedPaths[m.Path] = true
			}
			conflicts = append(conflicts, newConflict(
				shared.ConflictMigration,
				slot,
				nil,
				group[0].Path+":"+group[0].Hash,
				group[1].Path+":"+group[1].Hash,
				"",
			))
		}
	}

	// Deduplicate surviving migrations by content hash and sort numerically/lexicographically.
	seenHash := make(map[string]bool)
	ordered := []shared.MigrationChange{}
	for _, path := range slices.Sorted(maps.Keys(byPath)) {
		if conflictedPaths[path] {
			continue
		}
		m := byPath[path]
		if seenHash[m.Hash] {
			continue
		}
		seenHash[m.Hash] = true
		ordered = append(ordered, m)
	}

	sort.Slice(ordered, func(i, j int) bool {
		return compareMigrations(ordered[i], ordered[j]) < 0
	})

	return ordered, conflicts
}

func migrationSlotKey(m shared.MigrationChange) string {
	key := m.OrderKey
	if key == "" {
		key = m.Path
	}
	if num, ok := leadingNumber(key); ok {
		return strconv.FormatUint(num, 10)
	}
	return key
}

func compareMigrations(a, b shared.MigrationChange) int {
	ka := a.OrderKey
	if ka == "" {
		ka = a.Path
	}
	kb := b.OrderKey
	if kb == "" {
		kb = b.Path
	}
	na, okA := leadingNumber(ka)
	nb, okB := leadingNumber(kb)
	if okA && okB && na != nb {
		if na < nb {
			return -1
		}
		return 1
	}
	if ka != kb {
		return strings.Compare(ka, kb)
	}
	return strings.Compare(a.Path, b.Path)
}

func leadingNumber(s string) (uint64, bool) {
	i := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	if i == 0 {
		return 0, false
	}
	n, err := strconv.ParseUint(s[:i], 10, 64)
	if err != nil {
		return 0, false
	}
	return n, true
}

// BuildRowStatement builds a single parameterized INSERT, UPDATE, or DELETE statement for row.
// Values are strictly passed in Args (never string-interpolated).
func BuildRowStatement(row shared.RowChange, dialect SQLDialect) (ParameterizedSQL, error) {
	if strings.TrimSpace(row.Table) == "" {
		return ParameterizedSQL{}, errors.New("row change table is required")
	}
	if len(row.PK) == 0 {
		return ParameterizedSQL{}, fmt.Errorf("row change on %q requires primary key", row.Table)
	}
	tableSQL, err := quoteSQLTable(row.Table)
	if err != nil {
		return ParameterizedSQL{}, err
	}

	placeholder := func(index int) string {
		if dialect == DialectQuestionMark {
			return "?"
		}
		return fmt.Sprintf("$%d", index)
	}

	switch row.Op {
	case shared.RowOpInsert:
		if len(row.After) == 0 {
			return ParameterizedSQL{}, fmt.Errorf("insert on %q requires after values", row.Table)
		}
		cols := slices.Sorted(maps.Keys(row.After))
		quotedCols := make([]string, len(cols))
		placeholders := make([]string, len(cols))
		args := make([]any, len(cols))
		for i, col := range cols {
			q, err := quoteSQLIdent(col)
			if err != nil {
				return ParameterizedSQL{}, err
			}
			quotedCols[i] = q
			placeholders[i] = placeholder(i + 1)
			args[i] = normalizeSQLArg(row.After[col])
		}
		query := fmt.Sprintf("INSERT INTO %s (%s) VALUES (%s)",
			tableSQL,
			strings.Join(quotedCols, ", "),
			strings.Join(placeholders, ", "),
		)
		return ParameterizedSQL{Query: query, Args: args}, nil

	case shared.RowOpUpdate:
		if len(row.After) == 0 {
			return ParameterizedSQL{}, fmt.Errorf("update on %q requires after values", row.Table)
		}
		pkCols := slices.Sorted(maps.Keys(row.PK))
		pkSet := make(map[string]bool, len(pkCols))
		for _, k := range pkCols {
			pkSet[k] = true
		}

		allCols := slices.Sorted(maps.Keys(row.After))
		setCols := make([]string, 0, len(allCols))
		for _, c := range allCols {
			if !pkSet[c] {
				setCols = append(setCols, c)
			}
		}
		if len(setCols) == 0 {
			setCols = allCols
		}

		setParts := make([]string, len(setCols))
		args := make([]any, 0, len(setCols)+len(pkCols))
		idx := 1
		for i, col := range setCols {
			q, err := quoteSQLIdent(col)
			if err != nil {
				return ParameterizedSQL{}, err
			}
			setParts[i] = fmt.Sprintf("%s = %s", q, placeholder(idx))
			args = append(args, normalizeSQLArg(row.After[col]))
			idx++
		}

		whereParts := make([]string, len(pkCols))
		for i, col := range pkCols {
			q, err := quoteSQLIdent(col)
			if err != nil {
				return ParameterizedSQL{}, err
			}
			whereParts[i] = fmt.Sprintf("%s = %s", q, placeholder(idx))
			args = append(args, normalizeSQLArg(row.PK[col]))
			idx++
		}

		query := fmt.Sprintf("UPDATE %s SET %s WHERE %s",
			tableSQL,
			strings.Join(setParts, ", "),
			strings.Join(whereParts, " AND "),
		)
		return ParameterizedSQL{Query: query, Args: args}, nil

	case shared.RowOpDelete:
		pkCols := slices.Sorted(maps.Keys(row.PK))
		whereParts := make([]string, len(pkCols))
		args := make([]any, len(pkCols))
		for i, col := range pkCols {
			q, err := quoteSQLIdent(col)
			if err != nil {
				return ParameterizedSQL{}, err
			}
			whereParts[i] = fmt.Sprintf("%s = %s", q, placeholder(i+1))
			args[i] = normalizeSQLArg(row.PK[col])
		}
		query := fmt.Sprintf("DELETE FROM %s WHERE %s",
			tableSQL,
			strings.Join(whereParts, " AND "),
		)
		return ParameterizedSQL{Query: query, Args: args}, nil

	default:
		return ParameterizedSQL{}, fmt.Errorf("unsupported row op %q on %q", row.Op, row.Table)
	}
}

// BuildRowStatements builds parameterized SQL statements for every row change in order.
func BuildRowStatements(rows []shared.RowChange, dialect SQLDialect) ([]ParameterizedSQL, error) {
	out := make([]ParameterizedSQL, len(rows))
	for i, r := range rows {
		stmt, err := BuildRowStatement(r, dialect)
		if err != nil {
			return nil, fmt.Errorf("row[%d]: %w", i, err)
		}
		out[i] = stmt
	}
	return out, nil
}

// LoadMigrationScripts fetches migration SQL contents from blobs for each ordered migration.
func LoadMigrationScripts(ctx context.Context, blobs *BlobStore, migrations []shared.MigrationChange) ([]MigrationScript, error) {
	if len(migrations) == 0 {
		return nil, nil
	}
	if blobs == nil {
		return nil, errors.New("blob store is required to load migration scripts")
	}
	scripts := make([]MigrationScript, len(migrations))
	for i, m := range migrations {
		data, err := blobs.Get(ctx, m.Hash)
		if err != nil {
			return nil, fmt.Errorf("load migration %s (%s): %w", m.Path, m.Hash, err)
		}
		scripts[i] = MigrationScript{Meta: m, SQL: string(data)}
	}
	return scripts, nil
}

// ApplyDBMerge runs all migrations first, then applies all merged row changes inside one single
// SQL transaction. If any migration or row change fails, the entire transaction rolls back cleanly.
func ApplyDBMerge(ctx context.Context, runner SQLRunner, migrations []MigrationScript, rows []shared.RowChange) error {
	if runner == nil {
		return errors.New("sql runner is required")
	}
	stmts, err := BuildRowStatements(rows, runner.Dialect())
	if err != nil {
		return err
	}

	tx, err := runner.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin db merge tx: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback(ctx)
		}
	}()

	for _, m := range migrations {
		sqlText := strings.TrimSpace(m.SQL)
		if sqlText == "" {
			continue
		}
		if err := tx.Exec(ctx, sqlText); err != nil {
			return fmt.Errorf("apply migration %s: %w", m.Meta.Path, err)
		}
	}

	for i, stmt := range stmts {
		if err := tx.Exec(ctx, stmt.Query, stmt.Args...); err != nil {
			return fmt.Errorf("apply row[%d] on %s (%s): %w", i, rows[i].Table, rows[i].Op, err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit db merge tx: %w", err)
	}
	committed = true
	return nil
}

// ApplyDBMergePostgres connects to Postgres at dsn, loads ordered migrations from blobs,
// and executes migrations + row changes in one Postgres transaction.
func ApplyDBMergePostgres(ctx context.Context, dsn string, blobs *BlobStore, migrations []shared.MigrationChange, rows []shared.RowChange) error {
	if strings.TrimSpace(dsn) == "" {
		return errors.New("postgres DSN is required")
	}
	scripts, err := LoadMigrationScripts(ctx, blobs, migrations)
	if err != nil {
		return err
	}
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		return fmt.Errorf("connect postgres: %w", err)
	}
	defer func() { _ = conn.Close(ctx) }()

	return ApplyDBMerge(ctx, &pgxRunner{conn: conn}, scripts, rows)
}

// NewSQLDBRunner wraps a standard *sql.DB (such as SQLite in tests) as a SQLRunner.
func NewSQLDBRunner(db *sql.DB, dialect SQLDialect) SQLRunner {
	return &sqlDBRunner{db: db, dialect: dialect}
}

type sqlDBRunner struct {
	db      *sql.DB
	dialect SQLDialect
}

func (r *sqlDBRunner) Dialect() SQLDialect { return r.dialect }

func (r *sqlDBRunner) Begin(ctx context.Context) (SQLTx, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	return &sqlDBTx{tx: tx}, nil
}

type sqlDBTx struct {
	tx *sql.Tx
}

func (t *sqlDBTx) Exec(ctx context.Context, query string, args ...any) error {
	_, err := t.tx.ExecContext(ctx, query, args...)
	return err
}

func (t *sqlDBTx) Commit(context.Context) error   { return t.tx.Commit() }
func (t *sqlDBTx) Rollback(context.Context) error { return t.tx.Rollback() }

type pgxRunner struct {
	conn *pgx.Conn
}

func (r *pgxRunner) Dialect() SQLDialect { return DialectPostgres }

func (r *pgxRunner) Begin(ctx context.Context) (SQLTx, error) {
	tx, err := r.conn.Begin(ctx)
	if err != nil {
		return nil, err
	}
	return &pgxTx{tx: tx}, nil
}

type pgxTx struct {
	tx pgx.Tx
}

func (t *pgxTx) Exec(ctx context.Context, query string, args ...any) error {
	_, err := t.tx.Exec(ctx, query, args...)
	return err
}

func (t *pgxTx) Commit(ctx context.Context) error   { return t.tx.Commit(ctx) }
func (t *pgxTx) Rollback(ctx context.Context) error { return t.tx.Rollback(ctx) }

func quoteSQLTable(table string) (string, error) {
	parts := strings.Split(strings.TrimSpace(table), ".")
	quoted := make([]string, len(parts))
	for i, p := range parts {
		q, err := quoteSQLIdent(p)
		if err != nil {
			return "", err
		}
		quoted[i] = q
	}
	return strings.Join(quoted, "."), nil
}

func quoteSQLIdent(ident string) (string, error) {
	ident = strings.TrimSpace(ident)
	if ident == "" {
		return "", errors.New("sql identifier cannot be empty")
	}
	return `"` + strings.ReplaceAll(ident, `"`, `""`) + `"`, nil
}

// normalizeSQLArg converts composite JSON objects/slices to JSON strings so drivers accept them cleanly.
func normalizeSQLArg(v any) any {
	switch val := v.(type) {
	case map[string]any, []any:
		if b, err := json.Marshal(val); err == nil {
			return string(b)
		}
	}
	return v
}
