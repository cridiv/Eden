package history

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"sort"
	"strings"

	"github.com/cridiv/Eden/shared"
)

// Planner orchestrates lineage resolution, untracked-change checks, three-way comparison,
// and conflict resolution to answer POST /v1/diff and POST /v1/merge/plan.
type Planner struct {
	db    *DB
	blobs *BlobStore
}

// NewPlanner constructs a Planner backed by db and optional blobs store.
func NewPlanner(db *DB, blobs *BlobStore) (*Planner, error) {
	if db == nil {
		return nil, errors.New("history db is required")
	}
	return &Planner{db: db, blobs: blobs}, nil
}

// Diff compares two checkpoints or machines relative to their nearest common base.
func (p *Planner) Diff(ctx context.Context, req shared.DiffRequest) (shared.DiffResponse, error) {
	lin, err := FindCommonBase(ctx, p.db, req.A, req.B)
	if err != nil {
		return shared.DiffResponse{}, err
	}
	baseServices, err := p.baseServices(ctx, lin.Base)
	if err != nil {
		return shared.DiffResponse{}, err
	}
	diff, err := CompareThreeWay(ctx, p.blobs, lin.CommitsA, lin.CommitsB, baseServices...)
	if err != nil {
		return shared.DiffResponse{}, err
	}
	return shared.DiffResponse{
		BaseCheckpointID: lin.Base.ID,
		OnlyA:            diff.OnlyA,
		OnlyB:            diff.OnlyB,
		Conflicts:        diff.Conflicts,
	}, nil
}

// PlanMerge builds a MergePlan for forkA and forkB, enforcing untracked-change checks
// and applying any user-supplied conflict resolutions.
func (p *Planner) PlanMerge(ctx context.Context, req shared.MergePlanRequest) (shared.MergePlan, error) {
	untracked := make([]shared.UntrackedItem, 0, len(req.UntrackedA)+len(req.UntrackedB))
	untracked = append(untracked, req.UntrackedA...)
	untracked = append(untracked, req.UntrackedB...)

	if len(untracked) > 0 && !req.IgnoreUntracked {
		return shared.MergePlan{}, shared.APIError{
			Code:    shared.ErrCodeUntrackedChanges,
			Message: fmt.Sprintf("merge blocked: %d untracked change(s) must be committed or ignored", len(untracked)),
			Details: untracked,
		}
	}

	lin, err := FindCommonBase(ctx, p.db, req.ForkA, req.ForkB)
	if err != nil {
		return shared.MergePlan{}, err
	}

	baseServices, err := p.baseServices(ctx, lin.Base)
	if err != nil {
		return shared.MergePlan{}, err
	}

	diff, err := CompareThreeWay(ctx, p.blobs, lin.CommitsA, lin.CommitsB, baseServices...)
	if err != nil {
		return shared.MergePlan{}, err
	}

	actions := slices.Clone(diff.Actions)
	migrations := slices.Clone(diff.MigrationsInOrder)
	restartSet := make(map[string]bool, len(diff.ServicesToRestart))
	for _, svc := range diff.ServicesToRestart {
		restartSet[svc] = true
	}

	remainingConflicts := diff.Conflicts
	if len(req.Resolutions) > 0 {
		resByID, err := indexResolutions(req.Resolutions)
		if err != nil {
			return shared.MergePlan{}, err
		}
		netA := FlattenCommits(lin.CommitsA)
		netB := FlattenCommits(lin.CommitsB)

		remainingConflicts = make([]shared.Conflict, 0, len(diff.Conflicts))
		for _, c := range diff.Conflicts {
			res, ok := resByID[c.ID]
			if !ok {
				remainingConflicts = append(remainingConflicts, c)
				continue
			}
			if err := applyResolution(c, res, netA, netB, &actions, &migrations, restartSet); err != nil {
				return shared.MergePlan{}, err
			}
		}
	}

	sort.Slice(migrations, func(i, j int) bool {
		if migrations[i].OrderKey != migrations[j].OrderKey {
			return migrations[i].OrderKey < migrations[j].OrderKey
		}
		return migrations[i].Path < migrations[j].Path
	})

	servicesToRestart := slices.Sorted(maps.Keys(restartSet))
	if servicesToRestart == nil {
		servicesToRestart = []string{}
	}
	if actions == nil {
		actions = []shared.MergeAction{}
	}
	if remainingConflicts == nil {
		remainingConflicts = []shared.Conflict{}
	}
	if migrations == nil {
		migrations = []shared.MigrationChange{}
	}

	return shared.MergePlan{
		BaseCheckpointID:  lin.Base.ID,
		ForkA:             req.ForkA,
		ForkB:             req.ForkB,
		Actions:           actions,
		Conflicts:         remainingConflicts,
		MigrationsInOrder: migrations,
		ServicesToRestart: servicesToRestart,
		Untracked:         untracked,
	}, nil
}

// baseServices reconstructs the active service specs present at the base checkpoint
// so port collisions against existing base services are detected during three-way comparison.
func (p *Planner) baseServices(ctx context.Context, base shared.Checkpoint) ([]shared.ServiceSpec, error) {
	chain, err := ancestorChain(ctx, p.db, base)
	if err != nil {
		return nil, err
	}
	slices.Reverse(chain)

	commits, err := collectCommitsSinceBase(ctx, p.db, shared.Checkpoint{}, chain)
	if err != nil {
		return nil, err
	}

	net := FlattenCommits(commits)
	names := slices.Sorted(maps.Keys(net.Services))
	out := make([]shared.ServiceSpec, 0, len(names))
	for _, name := range names {
		sc := net.Services[name]
		if (sc.Action == shared.ServiceAdded || sc.Action == shared.ServiceUpdated) && sc.After != nil {
			out = append(out, *sc.After)
		}
	}
	return out, nil
}

func indexResolutions(list []shared.ConflictResolution) (map[string]shared.ConflictResolution, error) {
	out := make(map[string]shared.ConflictResolution, len(list))
	for _, r := range list {
		id := strings.TrimSpace(r.ConflictID)
		choice := strings.TrimSpace(strings.ToLower(r.Choice))
		if id == "" {
			return nil, shared.APIError{
				Code:    shared.ErrCodeInvalidRequest,
				Message: "conflict resolution is missing conflictId",
			}
		}
		switch choice {
		case "a", "b", "base", "custom":
			r.ConflictID = id
			r.Choice = choice
			out[id] = r
		default:
			return nil, shared.APIError{
				Code:    shared.ErrCodeInvalidRequest,
				Message: fmt.Sprintf("invalid resolution choice %q for %q (must be a, b, base, or custom)", r.Choice, id),
			}
		}
	}
	return out, nil
}

func applyResolution(
	c shared.Conflict,
	res shared.ConflictResolution,
	netA, netB NetChanges,
	actions *[]shared.MergeAction,
	migrations *[]shared.MigrationChange,
	restartSet map[string]bool,
) error {
	if res.Choice == "base" {
		return nil
	}

	if res.Choice == "custom" {
		return applyCustomResolution(c, res.Custom, netA, netB, actions)
	}

	side := netA
	if res.Choice == "b" {
		side = netB
	}

	switch c.Kind {
	case shared.ConflictFile:
		if f, ok := side.Files[c.Target]; ok {
			*actions = append(*actions, fileAction(f))
			return nil
		}
		if lf, ok := side.Lockfiles[c.Target]; ok {
			*actions = append(*actions, lockfileAction(lf))
			return nil
		}
		return nil

	case shared.ConflictPackage:
		if pkg, ok := side.Packages[c.Target]; ok {
			*actions = append(*actions, packageAction(pkg))
		}
		return nil

	case shared.ConflictMigration:
		if m, ok := side.Migrations[c.Target]; ok {
			*migrations = append(*migrations, m)
			*actions = append(*actions, shared.MergeAction{Kind: "run_migration", Target: m.Path, Value: m})
			return nil
		}
		for _, m := range side.Migrations {
			if m.OrderKey == c.Target {
				*migrations = append(*migrations, m)
				*actions = append(*actions, shared.MergeAction{Kind: "run_migration", Target: m.Path, Value: m})
				return nil
			}
		}
		return nil

	case shared.ConflictRowUpdate, shared.ConflictRowPKCollision, shared.ConflictRowDeleteUpdate:
		if r, ok := side.Rows[c.Target]; ok {
			*actions = append(*actions, rowAction(r))
		}
		return nil

	case shared.ConflictServicePort:
		var chosenName string
		if res.Choice == "a" {
			chosenName, _ = c.A.(string)
		} else {
			chosenName, _ = c.B.(string)
		}
		if chosenName == "" {
			chosenName = c.Target
		}
		if sc, ok := side.Services[chosenName]; ok {
			dummy := make(map[string]shared.ServiceSpec)
			applyServiceDecision(sc, dummy, actions, restartSet)
		}
		return nil
	}

	return nil
}

func applyCustomResolution(c shared.Conflict, custom any, netA, netB NetChanges, actions *[]shared.MergeAction) error {
	if custom == nil {
		return shared.APIError{
			Code:    shared.ErrCodeInvalidRequest,
			Message: fmt.Sprintf("custom resolution for %q requires a custom value", c.ID),
		}
	}

	switch c.Kind {
	case shared.ConflictFile:
		switch v := custom.(type) {
		case string:
			if strings.TrimSpace(v) == "" {
				return shared.APIError{Code: shared.ErrCodeInvalidRequest, Message: fmt.Sprintf("custom file hash for %q cannot be empty", c.ID)}
			}
			*actions = append(*actions, shared.MergeAction{
				Kind:   "write_file",
				Target: c.Target,
				Value:  map[string]any{"sha256": v, "executable": false},
			})
			return nil
		case map[string]any:
			sha, _ := v["sha256"].(string)
			if strings.TrimSpace(sha) == "" {
				return shared.APIError{Code: shared.ErrCodeInvalidRequest, Message: fmt.Sprintf("custom file resolution for %q missing sha256", c.ID)}
			}
			execFlag, _ := v["executable"].(bool)
			*actions = append(*actions, shared.MergeAction{
				Kind:   "write_file",
				Target: c.Target,
				Value:  map[string]any{"sha256": sha, "executable": execFlag},
			})
			return nil
		}

	case shared.ConflictPackage:
		if ver, ok := custom.(string); ok && strings.TrimSpace(ver) != "" {
			*actions = append(*actions, shared.MergeAction{
				Kind:   "install_package",
				Target: c.Target,
				Value:  map[string]any{"version": ver},
			})
			return nil
		}

	case shared.ConflictRowUpdate, shared.ConflictRowPKCollision, shared.ConflictRowDeleteUpdate:
		rowVals, ok := custom.(map[string]any)
		if !ok {
			break
		}
		ref, found := netA.Rows[c.Target]
		if !found {
			ref, found = netB.Rows[c.Target]
		}
		if !found {
			return shared.APIError{Code: shared.ErrCodeInvalidRequest, Message: fmt.Sprintf("cannot locate row key %q for custom resolution", c.Target)}
		}
		op := shared.RowOpUpdate
		if c.Kind == shared.ConflictRowPKCollision {
			op = shared.RowOpInsert
		}
		*actions = append(*actions, rowAction(shared.RowChange{
			Table:  ref.Table,
			PK:     ref.PK,
			Op:     op,
			Before: ref.Before,
			After:  rowVals,
		}))
		return nil
	}

	return shared.APIError{
		Code:    shared.ErrCodeInvalidRequest,
		Message: fmt.Sprintf("unsupported custom value for conflict %q (%s)", c.ID, c.Kind),
	}
}
