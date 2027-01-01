package sessiond

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/cridiv/Eden/platform/internal/capture"
	sessiondpb "github.com/cridiv/Eden/platform/internal/sessiond/pb"
	"github.com/cridiv/Eden/shared"
)

// Apply applies a merge plan on the merged fork.
func (s *Server) Apply(ctx context.Context, env *sessiondpb.Envelope) (*sessiondpb.Envelope, error) {
	var req shared.SessionApplyRequest
	if err := decodeEnvelope(env, &req); err != nil {
		return nil, err
	}

	s.mu.Lock()
	cfg := s.cfg
	stateDir := s.stateDir
	runner := s.runner
	if runner == nil {
		runner = osRunner{}
	}
	s.mu.Unlock()

	manifest, err := capture.LoadManifest(cfg.Manifest)
	if err != nil {
		return applyFailure("load manifest: %v", err)
	}
	workdir := manifestWorkdir(manifest)
	history := newHistoryClient(cfg.History)

	var actionMigrations []shared.MigrationChange
	var rows []shared.RowChange
	var addServices []shared.ServiceSpec
	var restartNames, removeNames []string

	for _, action := range req.Plan.Actions {
		switch action.Kind {
		case "write_file":
			if err := applyFile(ctx, history, workdir, action.Target, action.Value, true); err != nil {
				return applyFailure("write_file %s: %v", action.Target, err)
			}
		case "write_lockfile":
			if err := applyFile(ctx, history, workdir, action.Target, action.Value, false); err != nil {
				return applyFailure("write_lockfile %s: %v", action.Target, err)
			}
		case "delete_file":
			if err := deleteTrackedFile(workdir, action.Target); err != nil {
				return applyFailure("delete_file %s: %v", action.Target, err)
			}
		case "install_package":
			if err := applyPackage(ctx, runner, workdir, action.Target, action.Value); err != nil {
				return applyFailure("install_package %s: %v", action.Target, err)
			}
		case "run_migration":
			migration, err := migrationFromAction(action)
			if err != nil {
				return applyFailure("run_migration %s: %v", action.Target, err)
			}
			actionMigrations = append(actionMigrations, migration)
		case "apply_row":
			row, err := decodeActionValue[shared.RowChange](action.Value)
			if err != nil {
				return applyFailure("apply_row %s: %v", action.Target, err)
			}
			if row.Table == "" {
				row.Table = action.Target
			}
			rows = append(rows, row)
		case "add_service":
			spec, err := decodeActionValue[shared.ServiceSpec](action.Value)
			if err != nil {
				return applyFailure("add_service %s: %v", action.Target, err)
			}
			if spec.Name == "" {
				spec.Name = action.Target
			}
			addServices = append(addServices, spec)
		case "restart_service":
			restartNames = append(restartNames, action.Target)
		case "remove_service":
			removeNames = append(removeNames, action.Target)
		default:
			return applyFailure("unknown action kind %q", action.Kind)
		}
	}

	migrations := req.Plan.MigrationsInOrder
	if len(migrations) == 0 {
		migrations = actionMigrations
	}
	var appliedMigrations []string
	if len(migrations) > 0 {
		if err := applyMigrations(ctx, history, runner, manifest, workdir, migrations); err != nil {
			return applyFailure("migrations: %v", err)
		}
		for _, migration := range migrations {
			appliedMigrations = append(appliedMigrations, migration.Path)
		}
	}
	if len(rows) > 0 {
		if err := applyRows(ctx, runner, manifest, workdir, rows); err != nil {
			return applyFailure("rows: %v", err)
		}
	}

	s.mu.Lock()
	svcMgr := s.services
	if svcMgr == nil {
		svcMgr = newServiceManager(stateDir, workdir)
		s.services = svcMgr
	}
	s.mu.Unlock()

	// File actions may have rewritten the manifest (eden.yaml); reload it so
	// restarts and removals use the merged specs, not the base ones.
	if updated, err := capture.LoadManifest(cfg.Manifest); err != nil {
		return applyFailure("reload manifest: %v", err)
	} else {
		manifest = updated
	}

	specs := manifestServiceSpecs(manifest)
	var restarted []string
	for _, spec := range addServices {
		if err := svcMgr.Start(spec); err != nil {
			return applyFailure("add_service %s: %v", spec.Name, err)
		}
		restarted = append(restarted, spec.Name)
	}
	for _, name := range restartNames {
		spec, ok := specs[name]
		if !ok {
			return applyFailure("restart_service %s: no spec in manifest", name)
		}
		if err := svcMgr.Restart(spec); err != nil {
			return applyFailure("restart_service %s: %v", name, err)
		}
		restarted = append(restarted, name)
	}
	for _, name := range removeNames {
		if err := svcMgr.Stop(name); err != nil {
			return applyFailure("remove_service %s: %v", name, err)
		}
	}
	for _, name := range req.Plan.ServicesToRestart {
		if containsString(restarted, name) {
			continue
		}
		spec, ok := specs[name]
		if !ok {
			return applyFailure("restart_service %s: no spec in manifest", name)
		}
		if err := svcMgr.Restart(spec); err != nil {
			return applyFailure("restart_service %s: %v", name, err)
		}
		restarted = append(restarted, name)
	}

	return encodeEnvelope(shared.SessionApplyResponse{
		Applied:           true,
		MigrationsApplied: appliedMigrations,
		RestartedServices: dedupeStrings(restarted),
	})
}

// RunTests runs verification commands, defaulting to the manifest test command.
func (s *Server) RunTests(ctx context.Context, env *sessiondpb.Envelope) (*sessiondpb.Envelope, error) {
	var req shared.SessionRunTestsRequest
	if err := decodeEnvelope(env, &req); err != nil {
		return nil, err
	}
	s.mu.Lock()
	cfg := s.cfg
	runner := s.runner
	if runner == nil {
		runner = osRunner{}
	}
	s.mu.Unlock()

	manifest, err := capture.LoadManifest(cfg.Manifest)
	if err != nil {
		return nil, status.Errorf(codes.FailedPrecondition, "run tests: load manifest: %v", err)
	}
	commands := append([]string(nil), req.Commands...)
	if len(commands) == 0 && manifest.Test != "" {
		commands = []string{manifest.Test}
	}
	if len(commands) == 0 {
		return nil, status.Error(codes.InvalidArgument, "run tests: no test command")
	}
	workdir := manifestWorkdir(manifest)
	runCtx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()

	var output strings.Builder
	result := shared.TestPassed
	for _, command := range commands {
		output.WriteString("$ " + command + "\n")
		out, err := shellRun(runCtx, runner, workdir, command)
		output.WriteString(out)
		if err != nil {
			result = shared.TestFailed
			output.WriteString(fmt.Sprintf("\n[%v]\n", err))
			break
		}
	}

	s.mu.Lock()
	s.state.LastTests = result
	if err := saveState(s.stateDir, s.state); err != nil {
		s.mu.Unlock()
		return nil, status.Errorf(codes.Internal, "run tests: save state: %v", err)
	}
	s.mu.Unlock()

	return encodeEnvelope(shared.SessionRunTestsResponse{
		Status: result,
		Output: output.String(),
	})
}

func (s *Server) sealIncompleteLocked(ctx context.Context, req shared.SessionSealRequest) (*sessiondpb.Envelope, error) {
	if s.cfg.History == "" {
		return nil, status.Error(codes.FailedPrecondition, "seal: history URL is not configured")
	}
	history := newHistoryClient(s.cfg.History)
	why := req.Why
	if why == "" {
		why = "incomplete checkpoint"
	}
	commitID, err := newID("c_")
	if err != nil {
		return nil, status.Errorf(codes.Internal, "seal: commit id: %v", err)
	}
	var parent *string
	if s.state.LastCommitID != "" {
		p := s.state.LastCommitID
		parent = &p
	}
	now := time.Now().UTC()
	commit := shared.Commit{
		ID:        commitID,
		MachineID: s.state.MachineID,
		Parent:    parent,
		Actor:     "eden",
		Why:       why,
		Changes:   shared.ChangeSet{},
		Tests:     s.effectiveTestsLocked(),
		CreatedAt: now,
	}
	if err := commit.Validate(); err != nil {
		return nil, status.Errorf(codes.Internal, "seal: invalid commit: %v", err)
	}
	if err := history.CreateCommit(ctx, commit); err != nil {
		return nil, status.Errorf(codes.Unavailable, "seal: upload commit: %v", err)
	}
	checkpointID, err := newID("cp_")
	if err != nil {
		return nil, status.Errorf(codes.Internal, "seal: checkpoint id: %v", err)
	}
	checkpoint := shared.Checkpoint{
		ID:                 checkpointID,
		CommitID:           commit.ID,
		MachineID:          s.state.MachineID,
		PointID:            req.PointID,
		ParentCheckpointID: s.state.ParentCheckpointID,
		Complete:           false,
		CreatedAt:          now,
	}
	if err := checkpoint.Validate(); err != nil {
		return nil, status.Errorf(codes.Internal, "seal: invalid checkpoint: %v", err)
	}
	if err := history.CreateCheckpoint(ctx, checkpoint); err != nil {
		return nil, status.Errorf(codes.Unavailable, "seal: upload checkpoint: %v", err)
	}
	return encodeEnvelope(shared.SessionSealResponse{Checkpoint: checkpoint})
}

func (s *Server) effectiveTestsLocked() shared.TestStatus {
	if s.state.LastTests.Valid() {
		return s.state.LastTests
	}
	return shared.TestUnknown
}

func applyFailure(format string, args ...any) (*sessiondpb.Envelope, error) {
	return encodeEnvelope(shared.SessionApplyResponse{
		Applied: false,
		Error:   fmt.Sprintf(format, args...),
	})
}

func manifestWorkdir(m shared.Manifest) string {
	if len(m.Files) == 0 {
		return ""
	}
	first := m.Files[0]
	if info, err := os.Stat(first); err == nil && !info.IsDir() {
		return filepath.Dir(first)
	}
	return first
}

func manifestServiceSpecs(m shared.Manifest) map[string]shared.ServiceSpec {
	out := make(map[string]shared.ServiceSpec, len(m.Services))
	for _, spec := range m.Services {
		out[spec.Name] = spec
	}
	return out
}

func manifestDSN(m shared.Manifest) (string, error) {
	if m.Database.Postgres == nil || m.Database.Postgres.URLEnv == "" {
		return "", fmt.Errorf("no postgres config in manifest")
	}
	dsn := os.Getenv(m.Database.Postgres.URLEnv)
	if dsn == "" {
		return "", fmt.Errorf("environment %s is not set", m.Database.Postgres.URLEnv)
	}
	return dsn, nil
}

func applyFile(ctx context.Context, history *historyClient, workdir, target string, value any, allowExec bool) error {
	if err := safeRelativePath(target); err != nil {
		return err
	}
	data, _ := valueMap(value)
	hash, _ := data["sha256"].(string)
	if hash == "" {
		return fmt.Errorf("missing sha256 in action value")
	}
	blob, err := history.GetBlob(ctx, hash)
	if err != nil {
		return fmt.Errorf("get blob %s: %w", hash, err)
	}
	full := filepath.Join(workdir, filepath.FromSlash(target))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		return err
	}
	mode := os.FileMode(0o644)
	if allowExec {
		if exec, ok := data["executable"].(bool); ok && exec {
			mode = 0o755
		}
	}
	return os.WriteFile(full, blob, mode)
}

func deleteTrackedFile(workdir, target string) error {
	if err := safeRelativePath(target); err != nil {
		return err
	}
	err := os.Remove(filepath.Join(workdir, filepath.FromSlash(target)))
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

func safeRelativePath(target string) error {
	if target == "" {
		return fmt.Errorf("empty path")
	}
	clean := filepath.Clean(filepath.FromSlash(target))
	if filepath.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, ".."+string(os.PathSeparator)) {
		return fmt.Errorf("path %q escapes the tracked root", target)
	}
	return nil
}

func applyPackage(ctx context.Context, runner processRunner, workdir, target string, value any) error {
	manager, name, ok := strings.Cut(target, ":")
	if !ok || manager == "" || name == "" {
		return fmt.Errorf("target must be <manager>:<name>")
	}
	switch manager {
	case "npm":
		if actionBoolField(value, "removed") {
			out, err := runner.Run(ctx, workdir, "npm", []string{"uninstall", "--no-save", "--no-package-lock", name}, nil)
			if err != nil {
				return fmt.Errorf("npm uninstall %s: %w: %s", name, err, strings.TrimSpace(out))
			}
			return nil
		}
		version := actionStringField(value, "version")
		if version == "" {
			return fmt.Errorf("missing version")
		}
		spec := name + "@" + version
		out, err := runner.Run(ctx, workdir, "npm", []string{"install", "--no-save", "--no-package-lock", spec}, nil)
		if err != nil {
			return fmt.Errorf("npm install %s: %w: %s", spec, err, strings.TrimSpace(out))
		}
		return nil
	default:
		return fmt.Errorf("unsupported package manager %q", manager)
	}
}

func applyMigrations(ctx context.Context, history *historyClient, runner processRunner, manifest shared.Manifest, workdir string, migrations []shared.MigrationChange) error {
	dsn, err := manifestDSN(manifest)
	if err != nil {
		return err
	}
	var sql strings.Builder
	sql.WriteString("BEGIN;\n")
	for _, migration := range migrations {
		if migration.Hash == "" {
			return fmt.Errorf("migration %s has no hash", migration.Path)
		}
		blob, err := history.GetBlob(ctx, migration.Hash)
		if err != nil {
			return fmt.Errorf("get migration %s: %w", migration.Path, err)
		}
		sql.Write(blob)
		if !strings.HasSuffix(strings.TrimSpace(string(blob)), ";") {
			sql.WriteString(";")
		}
		sql.WriteString("\n")
	}
	sql.WriteString("COMMIT;\n")
	out, err := runner.Run(ctx, workdir, "psql", []string{dsn, "-v", "ON_ERROR_STOP=1"}, []byte(sql.String()))
	if err != nil {
		return fmt.Errorf("psql: %w: %s", err, strings.TrimSpace(out))
	}
	return nil
}

func applyRows(ctx context.Context, runner processRunner, manifest shared.Manifest, workdir string, rows []shared.RowChange) error {
	dsn, err := manifestDSN(manifest)
	if err != nil {
		return err
	}
	sql, err := buildRowsSQL(rows)
	if err != nil {
		return err
	}
	out, err := runner.Run(ctx, workdir, "psql", []string{dsn, "-v", "ON_ERROR_STOP=1"}, []byte(sql))
	if err != nil {
		return fmt.Errorf("psql: %w: %s", err, strings.TrimSpace(out))
	}
	return nil
}

func buildRowsSQL(rows []shared.RowChange) (string, error) {
	var sql strings.Builder
	sql.WriteString("BEGIN;\n")
	for _, row := range rows {
		if row.Table == "" {
			return "", fmt.Errorf("row change has empty table")
		}
		table := quoteIdent(row.Table)
		switch row.Op {
		case shared.RowOpInsert:
			if len(row.After) == 0 {
				return "", fmt.Errorf("insert on %s has no after values", row.Table)
			}
			cols := sortedMapKeys(row.After)
			values := make([]string, len(cols))
			for i, col := range cols {
				lit, err := sqlLiteral(row.After[col])
				if err != nil {
					return "", err
				}
				values[i] = lit
			}
			quoted := make([]string, len(cols))
			for i, col := range cols {
				quoted[i] = quoteIdent(col)
			}
			sql.WriteString(fmt.Sprintf("INSERT INTO %s (%s) VALUES (%s);\n", table, strings.Join(quoted, ", "), strings.Join(values, ", ")))
		case shared.RowOpUpdate:
			if len(row.After) == 0 {
				return "", fmt.Errorf("update on %s has no after values", row.Table)
			}
			var sets []string
			for _, col := range sortedMapKeys(row.After) {
				if _, isPK := row.PK[col]; isPK {
					continue
				}
				lit, err := sqlLiteral(row.After[col])
				if err != nil {
					return "", err
				}
				sets = append(sets, fmt.Sprintf("%s = %s", quoteIdent(col), lit))
			}
			if len(sets) == 0 {
				return "", fmt.Errorf("update on %s has no non-key columns", row.Table)
			}
			where, err := primaryKeyWhere(row.PK)
			if err != nil {
				return "", err
			}
			sql.WriteString(fmt.Sprintf("UPDATE %s SET %s WHERE %s;\n", table, strings.Join(sets, ", "), where))
		case shared.RowOpDelete:
			where, err := primaryKeyWhere(row.PK)
			if err != nil {
				return "", err
			}
			sql.WriteString(fmt.Sprintf("DELETE FROM %s WHERE %s;\n", table, where))
		default:
			return "", fmt.Errorf("unknown row op %q", row.Op)
		}
	}
	sql.WriteString("COMMIT;\n")
	return sql.String(), nil
}

func primaryKeyWhere(pk map[string]any) (string, error) {
	if len(pk) == 0 {
		return "", fmt.Errorf("row change has empty primary key")
	}
	parts := make([]string, 0, len(pk))
	for _, col := range sortedMapKeys(pk) {
		lit, err := sqlLiteral(pk[col])
		if err != nil {
			return "", err
		}
		parts = append(parts, fmt.Sprintf("%s = %s", quoteIdent(col), lit))
	}
	return strings.Join(parts, " AND "), nil
}

func sortedMapKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func quoteIdent(name string) string {
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}

func sqlLiteral(v any) (string, error) {
	switch val := v.(type) {
	case nil:
		return "NULL", nil
	case string:
		return "'" + strings.ReplaceAll(val, "'", "''") + "'", nil
	case bool:
		if val {
			return "TRUE", nil
		}
		return "FALSE", nil
	case float64:
		return strconv.FormatFloat(val, 'f', -1, 64), nil
	case json.Number:
		return val.String(), nil
	case int:
		return strconv.Itoa(val), nil
	case int64:
		return strconv.FormatInt(val, 10), nil
	case int32:
		return strconv.FormatInt(int64(val), 10), nil
	case uint64:
		return strconv.FormatUint(val, 10), nil
	default:
		data, err := json.Marshal(val)
		if err != nil {
			return "", err
		}
		return "'" + strings.ReplaceAll(string(data), "'", "''") + "'", nil
	}
}

func migrationFromAction(action shared.MergeAction) (shared.MigrationChange, error) {
	data, _ := valueMap(action.Value)
	hash, _ := data["sha256"].(string)
	if hash == "" {
		hash = actionStringField(action.Value, "hash")
	}
	orderKey, _ := data["orderKey"].(string)
	if orderKey == "" {
		orderKey = filepath.Base(action.Target)
	}
	if hash == "" {
		return shared.MigrationChange{}, fmt.Errorf("missing sha256")
	}
	return shared.MigrationChange{Path: action.Target, Hash: hash, OrderKey: orderKey}, nil
}

func valueMap(v any) (map[string]any, bool) {
	if v == nil {
		return nil, false
	}
	if m, ok := v.(map[string]any); ok {
		return m, true
	}
	data, err := json.Marshal(v)
	if err != nil {
		return nil, false
	}
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, false
	}
	return m, true
}

func actionStringField(v any, key string) string {
	if m, ok := valueMap(v); ok {
		if s, ok := m[key].(string); ok {
			return s
		}
	}
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}

func actionBoolField(v any, key string) bool {
	if m, ok := valueMap(v); ok {
		if b, ok := m[key].(bool); ok {
			return b
		}
	}
	return false
}

func decodeActionValue[T any](v any) (T, error) {
	var out T
	data, err := json.Marshal(v)
	if err != nil {
		return out, err
	}
	if err := json.Unmarshal(data, &out); err != nil {
		return out, err
	}
	return out, nil
}

func containsString(list []string, want string) bool {
	for _, item := range list {
		if item == want {
			return true
		}
	}
	return false
}

func dedupeStrings(list []string) []string {
	seen := map[string]struct{}{}
	out := make([]string, 0, len(list))
	for _, item := range list {
		if _, ok := seen[item]; ok {
			continue
		}
		seen[item] = struct{}{}
		out = append(out, item)
	}
	return out
}
