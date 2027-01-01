package history

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/cridiv/Eden/shared"
)

// LineageResult captures the shared base checkpoint between two forks and the commits made on each side since that base.
type LineageResult struct {
	Base     shared.Checkpoint
	TipA     shared.Checkpoint
	TipB     shared.Checkpoint
	CommitsA []shared.Commit
	CommitsB []shared.Commit
}

// ResolveCheckpoint resolves a reference that may be either a checkpoint ID or a machine ID.
// When given a machine ID, it prefers the latest complete checkpoint, falls back to the latest
// checkpoint (even if incomplete), and for untouched forks with no checkpoints yet resolves to
// the machine's recorded parent checkpoint.
func ResolveCheckpoint(ctx context.Context, db *DB, ref string) (shared.Checkpoint, error) {
	if db == nil {
		return shared.Checkpoint{}, errors.New("history db is required")
	}
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return shared.Checkpoint{}, shared.APIError{
			Code:    shared.ErrCodeInvalidRequest,
			Message: "checkpoint or machine reference is required",
		}
	}

	cp, err := db.GetCheckpoint(ctx, ref)
	if err == nil {
		return cp, nil
	}
	if !errors.Is(err, ErrNotFound) {
		return shared.Checkpoint{}, err
	}

	cp, err = db.LatestCompleteCheckpointByMachine(ctx, ref)
	if err == nil {
		return cp, nil
	}
	if !errors.Is(err, ErrNotFound) {
		return shared.Checkpoint{}, err
	}

	cp, err = db.LatestCheckpointByMachine(ctx, ref)
	if err == nil {
		return cp, nil
	}
	if !errors.Is(err, ErrNotFound) {
		return shared.Checkpoint{}, err
	}

	m, err := db.GetMachine(ctx, ref)
	if errors.Is(err, ErrNotFound) {
		return shared.Checkpoint{}, shared.APIError{
			Code:    shared.ErrCodeNotFound,
			Message: fmt.Sprintf("checkpoint or machine %q not found", ref),
		}
	}
	if err != nil {
		return shared.Checkpoint{}, err
	}

	if m.ParentCheckpointID == nil || strings.TrimSpace(*m.ParentCheckpointID) == "" {
		return shared.Checkpoint{}, shared.APIError{
			Code:    shared.ErrCodeNotFound,
			Message: fmt.Sprintf("machine %q has no checkpoints yet", ref),
		}
	}

	parentID := strings.TrimSpace(*m.ParentCheckpointID)
	parent, err := db.GetCheckpoint(ctx, parentID)
	if errors.Is(err, ErrNotFound) {
		return shared.Checkpoint{}, shared.APIError{
			Code:    shared.ErrCodeNotFound,
			Message: fmt.Sprintf("parent checkpoint %q for machine %q not found", parentID, ref),
		}
	}
	if err != nil {
		return shared.Checkpoint{}, err
	}
	return parent, nil
}

// FindCommonBase locates the nearest shared ancestor checkpoint (LCA) between refA and refB
// and collects the chronological commits made on each branch after that base.
//
// It returns structured shared.APIError values when:
//   - Either reference cannot be found (NOT_FOUND)
//   - Either tip checkpoint or the base checkpoint is incomplete (INCOMPLETE_CHECKPOINT)
//   - No shared ancestor checkpoint exists (UNRELATED_MACHINES)
func FindCommonBase(ctx context.Context, db *DB, refA, refB string) (LineageResult, error) {
	tipA, err := ResolveCheckpoint(ctx, db, refA)
	if err != nil {
		return LineageResult{}, err
	}
	if !tipA.Complete {
		return LineageResult{}, shared.APIError{
			Code:    shared.ErrCodeIncompleteCheckpoint,
			Message: fmt.Sprintf("checkpoint %q is incomplete and cannot be used as a merge input", tipA.ID),
		}
	}

	tipB, err := ResolveCheckpoint(ctx, db, refB)
	if err != nil {
		return LineageResult{}, err
	}
	if !tipB.Complete {
		return LineageResult{}, shared.APIError{
			Code:    shared.ErrCodeIncompleteCheckpoint,
			Message: fmt.Sprintf("checkpoint %q is incomplete and cannot be used as a merge input", tipB.ID),
		}
	}

	chainA, err := ancestorChain(ctx, db, tipA)
	if err != nil {
		return LineageResult{}, err
	}
	chainB, err := ancestorChain(ctx, db, tipB)
	if err != nil {
		return LineageResult{}, err
	}

	indexA := make(map[string]int, len(chainA))
	for i, cp := range chainA {
		indexA[cp.ID] = i
	}

	bestIdxA, bestIdxB := -1, -1
	bestDist := -1
	for j, cp := range chainB {
		i, ok := indexA[cp.ID]
		if !ok {
			continue
		}
		dist := i + j
		if bestIdxA == -1 || dist < bestDist || (dist == bestDist && i < bestIdxA) {
			bestIdxA = i
			bestIdxB = j
			bestDist = dist
		}
	}

	if bestIdxA == -1 {
		return LineageResult{}, shared.APIError{
			Code:    shared.ErrCodeUnrelatedMachines,
			Message: fmt.Sprintf("no common base checkpoint between %q and %q", refA, refB),
		}
	}

	base := chainA[bestIdxA]
	if !base.Complete {
		return LineageResult{}, shared.APIError{
			Code:    shared.ErrCodeIncompleteCheckpoint,
			Message: fmt.Sprintf("base checkpoint %q is incomplete and cannot be used as a merge input", base.ID),
		}
	}

	segA := slices.Clone(chainA[:bestIdxA])
	slices.Reverse(segA)
	segB := slices.Clone(chainB[:bestIdxB])
	slices.Reverse(segB)

	commitsA, err := collectCommitsSinceBase(ctx, db, base, segA)
	if err != nil {
		return LineageResult{}, err
	}
	commitsB, err := collectCommitsSinceBase(ctx, db, base, segB)
	if err != nil {
		return LineageResult{}, err
	}

	return LineageResult{
		Base:     base,
		TipA:     tipA,
		TipB:     tipB,
		CommitsA: commitsA,
		CommitsB: commitsB,
	}, nil
}

// ancestorChain walks backward from tip to the root checkpoint, returning [tip, ..., root].
func ancestorChain(ctx context.Context, db *DB, tip shared.Checkpoint) ([]shared.Checkpoint, error) {
	chain := []shared.Checkpoint{}
	visited := make(map[string]bool)
	cur := tip

	for {
		if visited[cur.ID] {
			break
		}
		visited[cur.ID] = true
		chain = append(chain, cur)

		parentID, err := parentCheckpointID(ctx, db, cur)
		if err != nil {
			return nil, err
		}
		if parentID == "" || visited[parentID] {
			break
		}

		parent, err := db.GetCheckpoint(ctx, parentID)
		if errors.Is(err, ErrNotFound) {
			break
		}
		if err != nil {
			return nil, err
		}
		cur = parent
	}

	return chain, nil
}

// parentCheckpointID determines the immediate ancestor checkpoint for cp.
// It checks earlier complete checkpoints on the same machine first so sequential captures on one
// machine link properly even when sessiond keeps cp.ParentCheckpointID pointing to the fork base.
func parentCheckpointID(ctx context.Context, db *DB, cp shared.Checkpoint) (string, error) {
	cps, err := db.ListCheckpointsByMachine(ctx, cp.MachineID)
	if err != nil {
		return "", err
	}
	pos := -1
	for i := range cps {
		if cps[i].ID == cp.ID {
			pos = i
			break
		}
	}
	for i := pos - 1; i >= 0; i-- {
		if cps[i].Complete {
			return cps[i].ID, nil
		}
	}

	if cp.ParentCheckpointID != nil && *cp.ParentCheckpointID != "" && *cp.ParentCheckpointID != cp.ID {
		return *cp.ParentCheckpointID, nil
	}

	m, err := db.GetMachine(ctx, cp.MachineID)
	if errors.Is(err, ErrNotFound) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if m.ParentCheckpointID != nil && *m.ParentCheckpointID != "" && *m.ParentCheckpointID != cp.ID {
		return *m.ParentCheckpointID, nil
	}
	return "", nil
}

// collectCommitsSinceBase walks commit chains for checkpoints after base, returning unique commits oldest -> newest.
func collectCommitsSinceBase(ctx context.Context, db *DB, base shared.Checkpoint, cpSegment []shared.Checkpoint) ([]shared.Commit, error) {
	seen := map[string]bool{base.CommitID: true}
	out := []shared.Commit{}

	for _, cp := range cpSegment {
		var batch []shared.Commit
		localSeen := make(map[string]bool)
		curID := cp.CommitID

		for curID != "" && !seen[curID] && !localSeen[curID] {
			localSeen[curID] = true
			c, err := db.GetCommit(ctx, curID)
			if errors.Is(err, ErrNotFound) {
				break
			}
			if err != nil {
				return nil, err
			}
			batch = append(batch, c)
			if c.Parent == nil {
				break
			}
			curID = *c.Parent
		}

		slices.Reverse(batch)
		for _, c := range batch {
			if !seen[c.ID] {
				seen[c.ID] = true
				out = append(out, c)
			}
		}
	}

	return out, nil
}
