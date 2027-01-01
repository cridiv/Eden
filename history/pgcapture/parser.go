package pgcapture

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/cridiv/Eden/shared"
)

// DecodedOp is the raw parsed representation of one Postgres test_decoding line.
type DecodedOp struct {
	Schema string
	Table  string // normalized: "orders" for public.orders, "other.orders" for non-public schemas
	Op     shared.RowOp
	Before map[string]any
	After  map[string]any
}

var ignoredSchemas = map[string]bool{
	"pg_catalog":         true,
	"information_schema": true,
	"pg_toast":           true,
}

var ignoredTables = map[string]bool{
	"schema_migrations":     true,
	"_migrations":           true,
	"migrations":            true,
	"goose_db_version":      true,
	"ar_internal_metadata":  true,
	"flyway_schema_history": true,
	"_prisma_migrations":    true,
	"knex_migrations":       true,
	"knex_migrations_lock":  true,
}

// IsIgnoredTable reports whether a schema/table pair should be skipped from row capture
// (internal Postgres tables and common migration bookkeeping tables).
func IsIgnoredTable(schema, table string) bool {
	s := strings.ToLower(strings.TrimSpace(schema))
	t := strings.ToLower(strings.TrimSpace(table))
	if ignoredSchemas[s] || strings.HasPrefix(s, "pg_temp") || strings.HasPrefix(s, "pg_toast") {
		return true
	}
	return ignoredTables[t]
}

// ParseLSN parses a Postgres WAL Log Sequence Number (e.g. "0/16B3748") into a comparable uint64.
func ParseLSN(lsn string) (uint64, error) {
	lsn = strings.TrimSpace(lsn)
	hiStr, loStr, ok := strings.Cut(lsn, "/")
	if !ok || hiStr == "" || loStr == "" {
		return 0, fmt.Errorf("invalid postgres LSN %q", lsn)
	}
	hi, err := strconv.ParseUint(hiStr, 16, 32)
	if err != nil {
		return 0, fmt.Errorf("invalid LSN upper part %q: %w", lsn, err)
	}
	lo, err := strconv.ParseUint(loStr, 16, 32)
	if err != nil {
		return 0, fmt.Errorf("invalid LSN lower part %q: %w", lsn, err)
	}
	return (hi << 32) | lo, nil
}

func formatLSN(v uint64) string {
	return fmt.Sprintf("%X/%X", v>>32, v&0xFFFFFFFF)
}

// CompareLSN compares two Postgres LSN strings, returning -1, 0, or +1.
func CompareLSN(a, b string) (int, error) {
	va, err := ParseLSN(a)
	if err != nil {
		return 0, err
	}
	vb, err := ParseLSN(b)
	if err != nil {
		return 0, err
	}
	switch {
	case va < vb:
		return -1, nil
	case va > vb:
		return 1, nil
	default:
		return 0, nil
	}
}

// NormalizeTableName formats schema+table as "table" for the public schema and "schema.table" otherwise.
func NormalizeTableName(schema, table string) string {
	schema = unquoteIdent(schema)
	table = unquoteIdent(table)
	if schema == "" || schema == "public" {
		return table
	}
	return schema + "." + table
}

// ParseTestDecodingLine parses one data line produced by Postgres's built-in test_decoding plugin.
// Transaction markers (BEGIN, COMMIT) and non-row messages return (nil, nil).
func ParseTestDecodingLine(line string) (*DecodedOp, error) {
	line = strings.TrimSpace(line)
	if line == "" || strings.HasPrefix(line, "BEGIN") || strings.HasPrefix(line, "COMMIT") {
		return nil, nil
	}
	if !strings.HasPrefix(line, "table ") {
		return nil, nil
	}

	rest := strings.TrimPrefix(line, "table ")
	schema, table, afterIdent, err := parseTableHeader(rest)
	if err != nil {
		return nil, err
	}

	afterIdent = strings.TrimSpace(afterIdent)
	var (
		op      shared.RowOp
		payload string
	)
	switch {
	case strings.HasPrefix(afterIdent, "INSERT:"):
		op = shared.RowOpInsert
		payload = strings.TrimSpace(strings.TrimPrefix(afterIdent, "INSERT:"))
	case strings.HasPrefix(afterIdent, "UPDATE:"):
		op = shared.RowOpUpdate
		payload = strings.TrimSpace(strings.TrimPrefix(afterIdent, "UPDATE:"))
	case strings.HasPrefix(afterIdent, "DELETE:"):
		op = shared.RowOpDelete
		payload = strings.TrimSpace(strings.TrimPrefix(afterIdent, "DELETE:"))
	default:
		return nil, nil
	}

	decoded := &DecodedOp{
		Schema: schema,
		Table:  NormalizeTableName(schema, table),
		Op:     op,
	}

	switch op {
	case shared.RowOpInsert:
		cols, err := parseColumns(payload)
		if err != nil {
			return nil, fmt.Errorf("parse INSERT on %s: %w", decoded.Table, err)
		}
		decoded.After = cols

	case shared.RowOpDelete:
		cols, err := parseColumns(payload)
		if err != nil {
			return nil, fmt.Errorf("parse DELETE on %s: %w", decoded.Table, err)
		}
		decoded.Before = cols

	case shared.RowOpUpdate:
		if strings.HasPrefix(payload, "old-key:") {
			oldPart, newPart, ok := splitOldNewTuple(strings.TrimSpace(strings.TrimPrefix(payload, "old-key:")))
			if !ok {
				return nil, fmt.Errorf("parse UPDATE on %s: missing new-tuple marker", decoded.Table)
			}
			beforeCols, err := parseColumns(oldPart)
			if err != nil {
				return nil, fmt.Errorf("parse UPDATE old-key on %s: %w", decoded.Table, err)
			}
			afterCols, err := parseColumns(newPart)
			if err != nil {
				return nil, fmt.Errorf("parse UPDATE new-tuple on %s: %w", decoded.Table, err)
			}
			decoded.Before = beforeCols
			decoded.After = afterCols
		} else {
			afterCols, err := parseColumns(payload)
			if err != nil {
				return nil, fmt.Errorf("parse UPDATE on %s: %w", decoded.Table, err)
			}
			decoded.After = afterCols
		}
	}

	return decoded, nil
}

// BuildRowChange converts a parsed DecodedOp into a shared.RowChange using the table's primary key columns.
// Returns (RowChange, false, nil) if the table is ignored or lacks primary key columns.
func BuildRowChange(op *DecodedOp, pkCols []string) (shared.RowChange, bool, error) {
	if op == nil {
		return shared.RowChange{}, false, nil
	}
	rawTable := op.Table
	if _, tbl, ok := strings.Cut(op.Table, "."); ok {
		rawTable = tbl
	}
	if IsIgnoredTable(op.Schema, rawTable) {
		return shared.RowChange{}, false, nil
	}
	if len(pkCols) == 0 {
		return shared.RowChange{}, false, nil
	}

	pk := make(map[string]any, len(pkCols))
	for _, col := range pkCols {
		if v, ok := lookupCol(op.After, col); ok {
			pk[col] = v
		} else if v, ok := lookupCol(op.Before, col); ok {
			pk[col] = v
		} else {
			return shared.RowChange{}, false, fmt.Errorf("row change on %s missing primary key column %q", op.Table, col)
		}
	}

	return shared.RowChange{
		Table:  op.Table,
		PK:     pk,
		Op:     op.Op,
		Before: op.Before,
		After:  op.After,
	}, true, nil
}

func lookupCol(m map[string]any, col string) (any, bool) {
	if m == nil {
		return nil, false
	}
	v, ok := m[col]
	return v, ok
}

// parseTableHeader reads `<schema>.<table>: <rest>` handling quoted identifiers.
func parseTableHeader(s string) (schema, table, rest string, err error) {
	i := 0
	readIdent := func() (string, error) {
		if i >= len(s) {
			return "", errors.New("unexpected end of table header")
		}
		if s[i] == '"' {
			i++
			var b strings.Builder
			for i < len(s) {
				if s[i] == '"' {
					if i+1 < len(s) && s[i+1] == '"' {
						b.WriteByte('"')
						i += 2
						continue
					}
					i++
					return b.String(), nil
				}
				b.WriteByte(s[i])
				i++
			}
			return "", errors.New("unterminated quoted identifier")
		}
		start := i
		for i < len(s) && s[i] != '.' && s[i] != ':' {
			i++
		}
		return s[start:i], nil
	}

	first, err := readIdent()
	if err != nil {
		return "", "", "", err
	}
	if i < len(s) && s[i] == '.' {
		i++
		second, err := readIdent()
		if err != nil {
			return "", "", "", err
		}
		schema = first
		table = second
	} else {
		schema = "public"
		table = first
	}

	if i >= len(s) || s[i] != ':' {
		return "", "", "", fmt.Errorf("missing ':' after table name in %q", s)
	}
	return schema, table, s[i+1:], nil
}

// splitOldNewTuple splits `... new-tuple: ...` outside single-quoted string literals.
func splitOldNewTuple(s string) (oldPart, newPart string, ok bool) {
	const marker = "new-tuple:"
	inQuotes := false
	for i := 0; i < len(s); i++ {
		if s[i] == '\'' {
			if inQuotes && i+1 < len(s) && s[i+1] == '\'' {
				i++
				continue
			}
			inQuotes = !inQuotes
			continue
		}
		if !inQuotes && strings.HasPrefix(s[i:], marker) {
			if i == 0 || s[i-1] == ' ' {
				return strings.TrimSpace(s[:i]), strings.TrimSpace(s[i+len(marker):]), true
			}
		}
	}
	return "", "", false
}

// parseColumns parses test_decoding column tokens: `col[type]:val col2[type]:'str'`.
func parseColumns(s string) (map[string]any, error) {
	cols := make(map[string]any)
	i := 0
	n := len(s)

	skipSpaces := func() {
		for i < n && (s[i] == ' ' || s[i] == '\t') {
			i++
		}
	}

	for {
		skipSpaces()
		if i >= n {
			break
		}

		// Read column name (possibly double-quoted) up to '['.
		var name string
		if s[i] == '"' {
			i++
			var b strings.Builder
			for i < n {
				if s[i] == '"' {
					if i+1 < n && s[i+1] == '"' {
						b.WriteByte('"')
						i += 2
						continue
					}
					i++
					break
				}
				b.WriteByte(s[i])
				i++
			}
			name = b.String()
		} else {
			start := i
			for i < n && s[i] != '[' {
				i++
			}
			name = s[start:i]
		}

		if i >= n || s[i] != '[' {
			return nil, fmt.Errorf("expected '[' after column %q in %q", name, s)
		}
		i++ // skip '['

		// Read type up to ']'.
		typeStart := i
		for i < n && s[i] != ']' {
			i++
		}
		if i >= n {
			return nil, fmt.Errorf("unterminated type for column %q", name)
		}
		pgType := strings.ToLower(strings.TrimSpace(s[typeStart:i]))
		i++ // skip ']'

		if i >= n || s[i] != ':' {
			return nil, fmt.Errorf("expected ':' after type for column %q", name)
		}
		i++ // skip ':'

		// Read value: either single-quoted string or unquoted token until space.
		var rawVal string
		quoted := false
		if i < n && s[i] == '\'' {
			quoted = true
			i++ // skip opening quote
			var b strings.Builder
			closed := false
			for i < n {
				if s[i] == '\'' {
					if i+1 < n && s[i+1] == '\'' {
						b.WriteByte('\'')
						i += 2
						continue
					}
					i++
					closed = true
					break
				}
				b.WriteByte(s[i])
				i++
			}
			if !closed {
				return nil, fmt.Errorf("unterminated string value for column %q", name)
			}
			rawVal = b.String()
		} else {
			start := i
			for i < n && s[i] != ' ' && s[i] != '\t' {
				i++
			}
			rawVal = s[start:i]
		}

		cols[name] = convertPGValue(pgType, rawVal, quoted)
	}

	return cols, nil
}

func convertPGValue(pgType, raw string, quoted bool) any {
	if !quoted && (raw == "null" || raw == "NULL") {
		return nil
	}
	if !quoted && raw == "unchanged-toast-datum" {
		return nil
	}

	switch pgType {
	case "integer", "bigint", "smallint", "int2", "int4", "int8":
		if v, err := strconv.ParseInt(raw, 10, 64); err == nil {
			return v
		}
	case "double precision", "real", "numeric", "decimal", "float4", "float8":
		if v, err := strconv.ParseFloat(raw, 64); err == nil {
			return v
		}
	case "boolean", "bool":
		if v, err := strconv.ParseBool(raw); err == nil {
			return v
		}
	case "json", "jsonb":
		var parsed any
		if err := json.Unmarshal([]byte(raw), &parsed); err == nil {
			return parsed
		}
	}
	return raw
}

func unquoteIdent(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		return strings.ReplaceAll(s[1:len(s)-1], `""`, `"`)
	}
	return s
}
