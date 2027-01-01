package history

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"sort"

	"github.com/cridiv/Eden/shared"
)

// NetChanges holds the flattened net effect of a sequence of commits on one branch.
type NetChanges struct {
	Files      map[string]shared.FileChange
	Lockfiles  map[string]shared.LockfileChange
	Packages   map[string]shared.PackageChange
	Migrations map[string]shared.MigrationChange
	Rows       map[string]shared.RowChange
	Services   map[string]shared.ServiceChange
}

// DiffResult contains the three-way comparison output between fork A and fork B.
type DiffResult struct {
	OnlyA             shared.ChangeSet
	OnlyB             shared.ChangeSet
	Actions           []shared.MergeAction
	Conflicts         []shared.Conflict
	MigrationsInOrder []shared.MigrationChange
	ServicesToRestart []string
}

// PackageKey returns the canonical lookup key for a package change.
func PackageKey(manager, name string) string {
	return manager + ":" + name
}

// RowKey returns the canonical lookup key for a database row change.
// Go's encoding/json sorts map keys deterministically, matching e.g. orders:{"id":1}.
func RowKey(table string, pk map[string]any) string {
	b, err := json.Marshal(pk)
	if err != nil {
		return table + ":"
	}
	return table + ":" + string(b)
}

// FlattenCommits collapses a chronological list of commits into a single NetChanges map.
// Operations that cancel each other out (e.g., edit then revert, insert then delete) are omitted.
func FlattenCommits(commits []shared.Commit) NetChanges {
	net := NetChanges{
		Files:      make(map[string]shared.FileChange),
		Lockfiles:  make(map[string]shared.LockfileChange),
		Packages:   make(map[string]shared.PackageChange),
		Migrations: make(map[string]shared.MigrationChange),
		Rows:       make(map[string]shared.RowChange),
		Services:   make(map[string]shared.ServiceChange),
	}

	for _, c := range commits {
		for _, f := range c.Changes.Files {
			if prev, ok := net.Files[f.Path]; ok {
				merged := shared.FileChange{
					Path:       f.Path,
					Kind:       f.Kind,
					Before:     prev.Before,
					After:      f.After,
					Executable: f.Executable,
				}
				if merged.Kind == "" {
					merged.Kind = prev.Kind
				}
				if merged.Executable == nil && merged.After != nil {
					merged.Executable = prev.Executable
				}
				if equalStrPtr(merged.Before, merged.After) && equalBoolPtr(prev.Executable, merged.Executable) {
					delete(net.Files, f.Path)
					continue
				}
				net.Files[f.Path] = merged
			} else {
				net.Files[f.Path] = f
			}
		}

		for _, lf := range c.Changes.Lockfiles {
			if prev, ok := net.Lockfiles[lf.Path]; ok {
				merged := shared.LockfileChange{
					Path:   lf.Path,
					Before: prev.Before,
					After:  lf.After,
				}
				if equalStrPtr(merged.Before, merged.After) {
					delete(net.Lockfiles, lf.Path)
					continue
				}
				net.Lockfiles[lf.Path] = merged
			} else {
				net.Lockfiles[lf.Path] = lf
			}
		}

		for _, p := range c.Changes.Packages {
			key := PackageKey(p.Manager, p.Name)
			if prev, ok := net.Packages[key]; ok {
				merged := shared.PackageChange{
					Manager: p.Manager,
					Name:    p.Name,
					Before:  prev.Before,
					After:   p.After,
				}
				if equalStrPtr(merged.Before, merged.After) {
					delete(net.Packages, key)
					continue
				}
				net.Packages[key] = merged
			} else {
				net.Packages[key] = p
			}
		}

		for _, m := range c.Changes.Database.Migrations {
			net.Migrations[m.Path] = m
		}

		for _, r := range c.Changes.Database.Rows {
			key := RowKey(r.Table, r.PK)
			if prev, ok := net.Rows[key]; ok {
				if merged, keep := collapseRow(prev, r); keep {
					net.Rows[key] = merged
				} else {
					delete(net.Rows, key)
				}
			} else {
				net.Rows[key] = r
			}
		}

		for _, s := range c.Changes.Services {
			if prev, ok := net.Services[s.Name]; ok {
				if merged, keep := collapseService(prev, s); keep {
					net.Services[s.Name] = merged
				} else {
					delete(net.Services, s.Name)
				}
			} else {
				net.Services[s.Name] = s
			}
		}
	}

	return net
}

func collapseRow(prev, next shared.RowChange) (shared.RowChange, bool) {
	switch prev.Op {
	case shared.RowOpInsert:
		switch next.Op {
		case shared.RowOpInsert, shared.RowOpUpdate:
			return shared.RowChange{
				Table:  next.Table,
				PK:     next.PK,
				Op:     shared.RowOpInsert,
				Before: nil,
				After:  next.After,
			}, true
		case shared.RowOpDelete:
			return shared.RowChange{}, false
		}
	case shared.RowOpUpdate:
		switch next.Op {
		case shared.RowOpInsert, shared.RowOpUpdate:
			if equalJSON(prev.Before, next.After) {
				return shared.RowChange{}, false
			}
			return shared.RowChange{
				Table:  next.Table,
				PK:     next.PK,
				Op:     shared.RowOpUpdate,
				Before: prev.Before,
				After:  next.After,
			}, true
		case shared.RowOpDelete:
			return shared.RowChange{
				Table:  next.Table,
				PK:     next.PK,
				Op:     shared.RowOpDelete,
				Before: prev.Before,
				After:  nil,
			}, true
		}
	case shared.RowOpDelete:
		switch next.Op {
		case shared.RowOpInsert, shared.RowOpUpdate:
			if equalJSON(prev.Before, next.After) {
				return shared.RowChange{}, false
			}
			return shared.RowChange{
				Table:  next.Table,
				PK:     next.PK,
				Op:     shared.RowOpUpdate,
				Before: prev.Before,
				After:  next.After,
			}, true
		case shared.RowOpDelete:
			return prev, true
		}
	}
	return next, true
}

func collapseService(prev, next shared.ServiceChange) (shared.ServiceChange, bool) {
	switch prev.Action {
	case shared.ServiceAdded:
		switch next.Action {
		case shared.ServiceAdded, shared.ServiceUpdated:
			return shared.ServiceChange{Name: next.Name, Action: shared.ServiceAdded, After: next.After}, true
		case shared.ServiceRestarted:
			return prev, true
		case shared.ServiceRemoved:
			return shared.ServiceChange{}, false
		}
	case shared.ServiceUpdated:
		switch next.Action {
		case shared.ServiceAdded, shared.ServiceUpdated:
			if equalServiceSpec(prev.Before, next.After) {
				return shared.ServiceChange{}, false
			}
			return shared.ServiceChange{Name: next.Name, Action: shared.ServiceUpdated, Before: prev.Before, After: next.After}, true
		case shared.ServiceRestarted:
			return prev, true
		case shared.ServiceRemoved:
			return shared.ServiceChange{Name: next.Name, Action: shared.ServiceRemoved, Before: prev.Before}, true
		}
	case shared.ServiceRestarted:
		switch next.Action {
		case shared.ServiceAdded, shared.ServiceUpdated:
			return shared.ServiceChange{Name: next.Name, Action: shared.ServiceUpdated, Before: next.Before, After: next.After}, true
		case shared.ServiceRestarted:
			return prev, true
		case shared.ServiceRemoved:
			return shared.ServiceChange{Name: next.Name, Action: shared.ServiceRemoved, Before: next.Before}, true
		}
	case shared.ServiceRemoved:
		switch next.Action {
		case shared.ServiceAdded, shared.ServiceUpdated:
			if equalServiceSpec(prev.Before, next.After) {
				return shared.ServiceChange{}, false
			}
			return shared.ServiceChange{Name: next.Name, Action: shared.ServiceUpdated, Before: prev.Before, After: next.After}, true
		case shared.ServiceRemoved, shared.ServiceRestarted:
			return prev, true
		}
	}
	return next, true
}

// CompareThreeWay flattens commitsA and commitsB since their shared base and compares
// files, lockfiles, packages, migrations, database rows, and services three ways.
//
// Emitted MergeAction values match the exact vocabulary consumed by platform/internal/sessiond/apply.go.
func CompareThreeWay(ctx context.Context, blobs *BlobStore, commitsA, commitsB []shared.Commit, baseServices ...shared.ServiceSpec) (DiffResult, error) {
	netA := FlattenCommits(commitsA)
	netB := FlattenCommits(commitsB)

	res := DiffResult{
		Actions:           []shared.MergeAction{},
		Conflicts:         []shared.Conflict{},
		MigrationsInOrder: []shared.MigrationChange{},
		ServicesToRestart: []string{},
	}

	if err := diffFiles(ctx, blobs, netA.Files, netB.Files, &res); err != nil {
		return DiffResult{}, err
	}
	diffLockfiles(netA.Lockfiles, netB.Lockfiles, &res)
	diffPackages(netA.Packages, netB.Packages, &res)
	diffMigrations(netA.Migrations, netB.Migrations, &res)
	diffRows(netA.Rows, netB.Rows, &res)
	diffServices(netA.Services, netB.Services, baseServices, &res)

	return res, nil
}

func diffFiles(ctx context.Context, blobs *BlobStore, filesA, filesB map[string]shared.FileChange, res *DiffResult) error {
	for _, path := range sortedUnionKeys(filesA, filesB) {
		a, inA := filesA[path]
		b, inB := filesB[path]

		switch {
		case inA && !inB:
			res.OnlyA.Files = append(res.OnlyA.Files, a)
			res.Actions = append(res.Actions, fileAction(a))
		case !inA && inB:
			res.OnlyB.Files = append(res.OnlyB.Files, b)
			res.Actions = append(res.Actions, fileAction(b))
		case equalStrPtr(a.After, b.After) && equalBoolPtr(a.Executable, b.Executable):
			res.Actions = append(res.Actions, fileAction(a))
		default:
			// Both changed differently.
			if a.After == nil || b.After == nil {
				res.Conflicts = append(res.Conflicts, newConflict(
					shared.ConflictFile,
					path,
					derefStr(firstNonNil(a.Before, b.Before)),
					derefOrNil(a.After),
					derefOrNil(b.After),
					"",
				))
				continue
			}

			isGit := a.Kind == shared.FileKindGit || b.Kind == shared.FileKindGit
			if isGit && blobs != nil {
				baseSHA := derefStr(firstNonNil(a.Before, b.Before))
				tm, err := MergeTextBlobs(ctx, blobs, baseSHA, *a.After, *b.After)
				if err != nil {
					if errors.Is(err, ErrNotFound) || errors.Is(err, ErrInvalidHash) {
						res.Conflicts = append(res.Conflicts, newConflict(
							shared.ConflictFile,
							path,
							derefOrNil(firstNonNil(a.Before, b.Before)),
							*a.After,
							*b.After,
							"",
						))
						continue
					}
					return fmt.Errorf("merge text file %s: %w", path, err)
				}
				if tm.Clean {
					merged := shared.FileChange{
						Path:       path,
						Kind:       shared.FileKindGit,
						Before:     firstNonNil(a.Before, b.Before),
						After:      &tm.MergedSHA256,
						Executable: firstNonNilBool(a.Executable, b.Executable),
					}
					res.Actions = append(res.Actions, fileAction(merged))
					continue
				}
				res.Conflicts = append(res.Conflicts, newConflict(
					shared.ConflictFile,
					path,
					derefOrNil(firstNonNil(a.Before, b.Before)),
					*a.After,
					*b.After,
					tm.Preview,
				))
				continue
			}

			res.Conflicts = append(res.Conflicts, newConflict(
				shared.ConflictFile,
				path,
				derefOrNil(firstNonNil(a.Before, b.Before)),
				*a.After,
				*b.After,
				"",
			))
		}
	}
	return nil
}

func diffLockfiles(lfA, lfB map[string]shared.LockfileChange, res *DiffResult) {
	for _, path := range sortedUnionKeys(lfA, lfB) {
		a, inA := lfA[path]
		b, inB := lfB[path]
		switch {
		case inA && !inB:
			res.OnlyA.Lockfiles = append(res.OnlyA.Lockfiles, a)
			res.Actions = append(res.Actions, lockfileAction(a))
		case !inA && inB:
			res.OnlyB.Lockfiles = append(res.OnlyB.Lockfiles, b)
			res.Actions = append(res.Actions, lockfileAction(b))
		case equalStrPtr(a.After, b.After):
			res.Actions = append(res.Actions, lockfileAction(a))
		default:
			res.Conflicts = append(res.Conflicts, newConflict(
				shared.ConflictFile,
				path,
				derefOrNil(firstNonNil(a.Before, b.Before)),
				derefOrNil(a.After),
				derefOrNil(b.After),
				"",
			))
		}
	}
}

func diffPackages(pkgA, pkgB map[string]shared.PackageChange, res *DiffResult) {
	for _, key := range sortedUnionKeys(pkgA, pkgB) {
		a, inA := pkgA[key]
		b, inB := pkgB[key]
		switch {
		case inA && !inB:
			res.OnlyA.Packages = append(res.OnlyA.Packages, a)
			res.Actions = append(res.Actions, packageAction(a))
		case !inA && inB:
			res.OnlyB.Packages = append(res.OnlyB.Packages, b)
			res.Actions = append(res.Actions, packageAction(b))
		case equalStrPtr(a.After, b.After):
			res.Actions = append(res.Actions, packageAction(a))
		default:
			res.Conflicts = append(res.Conflicts, newConflict(
				shared.ConflictPackage,
				key,
				derefOrNil(firstNonNil(a.Before, b.Before)),
				derefOrNil(a.After),
				derefOrNil(b.After),
				"",
			))
		}
	}
}

func diffMigrations(migA, migB map[string]shared.MigrationChange, res *DiffResult) {
	accepted := make(map[string]shared.MigrationChange)
	conflictedPaths := make(map[string]bool)

	for _, path := range sortedUnionKeys(migA, migB) {
		a, inA := migA[path]
		b, inB := migB[path]
		switch {
		case inA && !inB:
			res.OnlyA.Database.Migrations = append(res.OnlyA.Database.Migrations, a)
			accepted[path] = a
		case !inA && inB:
			res.OnlyB.Database.Migrations = append(res.OnlyB.Database.Migrations, b)
			accepted[path] = b
		case a.Hash == b.Hash:
			accepted[path] = a
		default:
			conflictedPaths[path] = true
			res.Conflicts = append(res.Conflicts, newConflict(
				shared.ConflictMigration,
				path,
				nil,
				a.Hash,
				b.Hash,
				"",
			))
		}
	}

	// Detect distinct paths sharing the same OrderKey with different contents.
	byOrderKey := make(map[string][]shared.MigrationChange)
	for _, m := range accepted {
		byOrderKey[m.OrderKey] = append(byOrderKey[m.OrderKey], m)
	}
	orderKeys := slices.Sorted(maps.Keys(byOrderKey))
	for _, ok := range orderKeys {
		group := byOrderKey[ok]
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
			res.Conflicts = append(res.Conflicts, newConflict(
				shared.ConflictMigration,
				ok,
				nil,
				group[0].Path+":"+group[0].Hash,
				group[1].Path+":"+group[1].Hash,
				"",
			))
		}
	}

	var ordered []shared.MigrationChange
	for path, m := range accepted {
		if conflictedPaths[path] {
			continue
		}
		ordered = append(ordered, m)
	}
	sort.Slice(ordered, func(i, j int) bool {
		if ordered[i].OrderKey != ordered[j].OrderKey {
			return ordered[i].OrderKey < ordered[j].OrderKey
		}
		return ordered[i].Path < ordered[j].Path
	})

	for _, m := range ordered {
		res.MigrationsInOrder = append(res.MigrationsInOrder, m)
		res.Actions = append(res.Actions, shared.MergeAction{
			Kind:   "run_migration",
			Target: m.Path,
			Value:  m,
		})
	}
}

func diffRows(rowsA, rowsB map[string]shared.RowChange, res *DiffResult) {
	for _, key := range sortedUnionKeys(rowsA, rowsB) {
		a, inA := rowsA[key]
		b, inB := rowsB[key]
		switch {
		case inA && !inB:
			res.OnlyA.Database.Rows = append(res.OnlyA.Database.Rows, a)
			res.Actions = append(res.Actions, rowAction(a))
		case !inA && inB:
			res.OnlyB.Database.Rows = append(res.OnlyB.Database.Rows, b)
			res.Actions = append(res.Actions, rowAction(b))
		default:
			if a.Op == shared.RowOpDelete && b.Op == shared.RowOpDelete {
				res.Actions = append(res.Actions, rowAction(a))
				continue
			}
			if a.Op == shared.RowOpDelete || b.Op == shared.RowOpDelete {
				baseVal := a.Before
				if baseVal == nil {
					baseVal = b.Before
				}
				var valA, valB any
				if a.Op != shared.RowOpDelete {
					valA = a.After
				}
				if b.Op != shared.RowOpDelete {
					valB = b.After
				}
				res.Conflicts = append(res.Conflicts, newConflict(
					shared.ConflictRowDeleteUpdate,
					key,
					baseVal,
					valA,
					valB,
					"",
				))
				continue
			}
			if equalJSON(a.After, b.After) {
				res.Actions = append(res.Actions, rowAction(a))
				continue
			}
			kind := shared.ConflictRowUpdate
			var baseVal any
			if a.Op == shared.RowOpInsert && b.Op == shared.RowOpInsert {
				kind = shared.ConflictRowPKCollision
			} else {
				if a.Before != nil {
					baseVal = a.Before
				} else {
					baseVal = b.Before
				}
			}
			res.Conflicts = append(res.Conflicts, newConflict(
				kind,
				key,
				baseVal,
				a.After,
				b.After,
				"",
			))
		}
	}
}

func diffServices(svcA, svcB map[string]shared.ServiceChange, baseServices []shared.ServiceSpec, res *DiffResult) {
	surviving := make(map[string]shared.ServiceSpec, len(baseServices))
	for _, spec := range baseServices {
		surviving[spec.Name] = spec
	}

	pendingActions := make([]shared.MergeAction, 0)
	restartSet := make(map[string]bool)
	serviceSide := make(map[string]string) // tracks "a", "b", or "both" for deterministic port conflicts

	for _, name := range sortedUnionKeys(svcA, svcB) {
		a, inA := svcA[name]
		b, inB := svcB[name]
		switch {
		case inA && !inB:
			res.OnlyA.Services = append(res.OnlyA.Services, a)
			applyServiceDecision(a, surviving, &pendingActions, restartSet)
			serviceSide[name] = "a"
		case !inA && inB:
			res.OnlyB.Services = append(res.OnlyB.Services, b)
			applyServiceDecision(b, surviving, &pendingActions, restartSet)
			serviceSide[name] = "b"
		default:
			if a.Action == shared.ServiceRestarted && b.Action == shared.ServiceRestarted {
				restartSet[name] = true
				pendingActions = append(pendingActions, shared.MergeAction{Kind: "restart_service", Target: name})
				continue
			}
			if a.Action == shared.ServiceRestarted {
				applyServiceDecision(b, surviving, &pendingActions, restartSet)
				serviceSide[name] = "b"
				continue
			}
			if b.Action == shared.ServiceRestarted {
				applyServiceDecision(a, surviving, &pendingActions, restartSet)
				serviceSide[name] = "a"
				continue
			}
			if a.Action == shared.ServiceRemoved && b.Action == shared.ServiceRemoved {
				delete(surviving, name)
				pendingActions = append(pendingActions, shared.MergeAction{Kind: "remove_service", Target: name})
				continue
			}
			if equalServiceSpec(a.After, b.After) && a.Action == b.Action {
				applyServiceDecision(a, surviving, &pendingActions, restartSet)
				serviceSide[name] = "both"
				continue
			}
			// Divergent edits to the same service name.
			var baseVal any
			if a.Before != nil {
				baseVal = *a.Before
			} else if b.Before != nil {
				baseVal = *b.Before
			}
			var portVal int
			if a.After != nil && a.After.Port != nil {
				portVal = *a.After.Port
			} else if b.After != nil && b.After.Port != nil {
				portVal = *b.After.Port
			}
			target := name
			if portVal > 0 {
				target = fmt.Sprintf("port:%d", portVal)
			}
			res.Conflicts = append(res.Conflicts, newConflict(
				shared.ConflictServicePort,
				target,
				baseVal,
				serviceSpecOrNil(a.After),
				serviceSpecOrNil(b.After),
				"",
			))
		}
	}

	// Check port uniqueness across all surviving services.
	byPort := make(map[int][]string)
	for name, spec := range surviving {
		if spec.Port != nil && *spec.Port > 0 {
			byPort[*spec.Port] = append(byPort[*spec.Port], name)
		}
	}

	conflictedServices := make(map[string]bool)
	ports := slices.Sorted(maps.Keys(byPort))
	for _, port := range ports {
		names := byPort[port]
		if len(names) < 2 {
			continue
		}
		sort.Strings(names)
		// Order A before B when known so Conflict.A / Conflict.B match branch sides.
		first, second := names[0], names[1]
		if serviceSide[first] == "b" && serviceSide[second] == "a" {
			first, second = second, first
		}
		for _, n := range names {
			conflictedServices[n] = true
			delete(restartSet, n)
		}
		res.Conflicts = append(res.Conflicts, newConflict(
			shared.ConflictServicePort,
			fmt.Sprintf("port:%d", port),
			nil,
			first,
			second,
			"",
		))
	}

	for _, act := range pendingActions {
		if conflictedServices[act.Target] {
			continue
		}
		res.Actions = append(res.Actions, act)
	}

	res.ServicesToRestart = slices.Sorted(maps.Keys(restartSet))
	if res.ServicesToRestart == nil {
		res.ServicesToRestart = []string{}
	}
}

func applyServiceDecision(sc shared.ServiceChange, surviving map[string]shared.ServiceSpec, actions *[]shared.MergeAction, restartSet map[string]bool) {
	switch sc.Action {
	case shared.ServiceAdded:
		if sc.After != nil {
			surviving[sc.Name] = *sc.After
			*actions = append(*actions, shared.MergeAction{
				Kind:   "add_service",
				Target: sc.Name,
				Value:  *sc.After,
			})
			restartSet[sc.Name] = true
		}
	case shared.ServiceUpdated:
		if sc.After != nil {
			surviving[sc.Name] = *sc.After
		}
		restartSet[sc.Name] = true
		*actions = append(*actions, shared.MergeAction{
			Kind:   "restart_service",
			Target: sc.Name,
		})
	case shared.ServiceRestarted:
		restartSet[sc.Name] = true
		*actions = append(*actions, shared.MergeAction{
			Kind:   "restart_service",
			Target: sc.Name,
		})
	case shared.ServiceRemoved:
		delete(surviving, sc.Name)
		*actions = append(*actions, shared.MergeAction{
			Kind:   "remove_service",
			Target: sc.Name,
		})
	}
}

func fileAction(f shared.FileChange) shared.MergeAction {
	if f.After == nil {
		return shared.MergeAction{Kind: "delete_file", Target: f.Path}
	}
	execFlag := false
	if f.Executable != nil {
		execFlag = *f.Executable
	}
	return shared.MergeAction{
		Kind:   "write_file",
		Target: f.Path,
		Value: map[string]any{
			"sha256":     *f.After,
			"executable": execFlag,
		},
	}
}

func lockfileAction(lf shared.LockfileChange) shared.MergeAction {
	if lf.After == nil {
		return shared.MergeAction{Kind: "delete_file", Target: lf.Path}
	}
	return shared.MergeAction{
		Kind:   "write_lockfile",
		Target: lf.Path,
		Value:  map[string]any{"sha256": *lf.After},
	}
}

func packageAction(p shared.PackageChange) shared.MergeAction {
	val := map[string]any{}
	if p.After != nil {
		val["version"] = *p.After
	} else {
		val["removed"] = true
	}
	return shared.MergeAction{
		Kind:   "install_package",
		Target: PackageKey(p.Manager, p.Name),
		Value:  val,
	}
}

func rowAction(r shared.RowChange) shared.MergeAction {
	return shared.MergeAction{
		Kind:   "apply_row",
		Target: r.Table,
		Value:  r,
	}
}

func newConflict(kind shared.ConflictKind, target string, base, a, b any, preview string) shared.Conflict {
	return shared.Conflict{
		ID:      fmt.Sprintf("conflict:%s:%s", kind, target),
		Kind:    kind,
		Target:  target,
		Base:    base,
		A:       a,
		B:       b,
		Preview: preview,
	}
}

func sortedUnionKeys[V any](a, b map[string]V) []string {
	seen := make(map[string]struct{}, len(a)+len(b))
	for k := range a {
		seen[k] = struct{}{}
	}
	for k := range b {
		seen[k] = struct{}{}
	}
	keys := make([]string, 0, len(seen))
	for k := range seen {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func equalStrPtr(a, b *string) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	return *a == *b
}

func equalBoolPtr(a, b *bool) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	return *a == *b
}

func equalJSON(a, b any) bool {
	ba, errA := json.Marshal(a)
	bb, errB := json.Marshal(b)
	if errA != nil || errB != nil {
		return false
	}
	return string(ba) == string(bb)
}

func equalServiceSpec(a, b *shared.ServiceSpec) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	if a.Name != b.Name || a.Start != b.Start {
		return false
	}
	if a.Port == nil && b.Port == nil {
		return true
	}
	if a.Port == nil || b.Port == nil {
		return false
	}
	return *a.Port == *b.Port
}

func firstNonNil(a, b *string) *string {
	if a != nil {
		return a
	}
	return b
}

func firstNonNilBool(a, b *bool) *bool {
	if a != nil {
		return a
	}
	return b
}

func derefStr(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func derefOrNil(p *string) any {
	if p == nil {
		return nil
	}
	return *p
}

func serviceSpecOrNil(p *shared.ServiceSpec) any {
	if p == nil {
		return nil
	}
	return *p
}
