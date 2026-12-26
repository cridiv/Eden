package shared

import (
	"errors"
	"fmt"
	"time"
)

// TestStatus records the outcome of running verification tests for a commit.
type TestStatus string

const (
	TestPassed  TestStatus = "passed"
	TestFailed  TestStatus = "failed"
	TestSkipped TestStatus = "skipped"
	TestUnknown TestStatus = "unknown"
)

// Valid reports whether s is a known TestStatus value.
func (s TestStatus) Valid() bool {
	switch s {
	case TestPassed, TestFailed, TestSkipped, TestUnknown:
		return true
	default:
		return false
	}
}

// FileKind distinguishes Git-tracked code files from other declared files.
type FileKind string

const (
	FileKindGit   FileKind = "git"
	FileKindOther FileKind = "file"
)

// FileChange represents a single file added, modified, or deleted in a commit.
// Before is nil when added; After is nil when deleted.
type FileChange struct {
	Path       string   `json:"path"`
	Kind       FileKind `json:"kind"`
	Before     *string  `json:"before,omitempty"`
	After      *string  `json:"after,omitempty"`
	Executable *bool    `json:"executable,omitempty"`
}

// PackageChange records a package addition, version change, or removal.
type PackageChange struct {
	Manager string  `json:"manager"`
	Name    string  `json:"name"`
	Before  *string `json:"before,omitempty"`
	After   *string `json:"after,omitempty"`
}

// LockfileChange records a hash change on a package manager lockfile.
type LockfileChange struct {
	Path   string  `json:"path"`
	Before *string `json:"before,omitempty"`
	After  *string `json:"after,omitempty"`
}

// MigrationChange records a database schema migration file.
type MigrationChange struct {
	Path     string `json:"path"`
	Hash     string `json:"hash"`
	OrderKey string `json:"orderKey"`
}

// RowOp identifies the kind of database row mutation.
type RowOp string

const (
	RowOpInsert RowOp = "insert"
	RowOpUpdate RowOp = "update"
	RowOpDelete RowOp = "delete"
)

// Valid reports whether op is a supported RowOp.
func (op RowOp) Valid() bool {
	switch op {
	case RowOpInsert, RowOpUpdate, RowOpDelete:
		return true
	default:
		return false
	}
}

// RowChange records a single Postgres row change captured via logical decoding.
type RowChange struct {
	Table  string         `json:"table"`
	PK     map[string]any `json:"pk"`
	Op     RowOp          `json:"op"`
	Before map[string]any `json:"before,omitempty"`
	After  map[string]any `json:"after,omitempty"`
}

// DatabaseChanges groups schema migrations and row-level mutations.
type DatabaseChanges struct {
	Migrations []MigrationChange `json:"migrations,omitempty"`
	Rows       []RowChange       `json:"rows,omitempty"`
}

// ServiceAction describes what happened to a declared service.
type ServiceAction string

const (
	ServiceAdded     ServiceAction = "added"
	ServiceRemoved   ServiceAction = "removed"
	ServiceUpdated   ServiceAction = "updated"
	ServiceRestarted ServiceAction = "restarted"
)

// Valid reports whether a is a supported ServiceAction.
func (a ServiceAction) Valid() bool {
	switch a {
	case ServiceAdded, ServiceRemoved, ServiceUpdated, ServiceRestarted:
		return true
	default:
		return false
	}
}

// ServiceSpec mirrors a service entry in eden.yaml.
type ServiceSpec struct {
	Name  string `json:"name" yaml:"name"`
	Start string `json:"start" yaml:"start"`
	Port  *int   `json:"port,omitempty" yaml:"port,omitempty"`
}

// ServiceChange records a lifecycle or configuration change to a service.
type ServiceChange struct {
	Name   string        `json:"name"`
	Action ServiceAction `json:"action"`
	Before *ServiceSpec  `json:"before,omitempty"`
	After  *ServiceSpec  `json:"after,omitempty"`
}

// ChangeSet holds everything recorded in one commit.
type ChangeSet struct {
	Files     []FileChange     `json:"files,omitempty"`
	Packages  []PackageChange  `json:"packages,omitempty"`
	Lockfiles []LockfileChange `json:"lockfiles,omitempty"`
	Database  DatabaseChanges  `json:"database,omitempty"`
	Services  []ServiceChange  `json:"services,omitempty"`
}

// Commit is one recorded step on a tracked machine: who, why, and what changed.
// Ran is stored for human context only and is never replayed during a merge.
type Commit struct {
	ID        string     `json:"id"`
	MachineID string     `json:"machineId"`
	Parent    *string    `json:"parent,omitempty"`
	Actor     string     `json:"actor"`
	Why       string     `json:"why"`
	Ran       string     `json:"ran,omitempty"`
	Changes   ChangeSet  `json:"changes"`
	Tests     TestStatus `json:"tests"`
	CreatedAt time.Time  `json:"createdAt"`
}

// Validate checks that required commit fields and nested records are well-formed.
func (c Commit) Validate() error {
	if c.ID == "" {
		return errors.New("commit id is required")
	}
	if c.MachineID == "" {
		return errors.New("commit machineId is required")
	}
	if c.Actor == "" {
		return errors.New("commit actor is required")
	}
	if c.Why == "" {
		return errors.New("commit why is required")
	}
	if !c.Tests.Valid() {
		return fmt.Errorf("commit %s has invalid test status %q", c.ID, c.Tests)
	}
	if c.CreatedAt.IsZero() {
		return fmt.Errorf("commit %s is missing createdAt", c.ID)
	}
	for i, f := range c.Changes.Files {
		if f.Path == "" {
			return fmt.Errorf("commit %s file[%d] is missing path", c.ID, i)
		}
		if f.Kind != FileKindGit && f.Kind != FileKindOther {
			return fmt.Errorf("commit %s file %q has invalid kind %q", c.ID, f.Path, f.Kind)
		}
		if f.Before == nil && f.After == nil {
			return fmt.Errorf("commit %s file %q must have before or after hash", c.ID, f.Path)
		}
	}
	for i, p := range c.Changes.Packages {
		if p.Manager == "" || p.Name == "" {
			return fmt.Errorf("commit %s package[%d] must have manager and name", c.ID, i)
		}
	}
	for i, m := range c.Changes.Database.Migrations {
		if m.Path == "" || m.Hash == "" || m.OrderKey == "" {
			return fmt.Errorf("commit %s migration[%d] must have path, hash, and orderKey", c.ID, i)
		}
	}
	for i, r := range c.Changes.Database.Rows {
		if r.Table == "" {
			return fmt.Errorf("commit %s row[%d] is missing table", c.ID, i)
		}
		if len(r.PK) == 0 {
			return fmt.Errorf("commit %s row[%d] on %q is missing primary key", c.ID, i, r.Table)
		}
		if !r.Op.Valid() {
			return fmt.Errorf("commit %s row[%d] on %q has invalid op %q", c.ID, i, r.Table, r.Op)
		}
	}
	for i, s := range c.Changes.Services {
		if s.Name == "" {
			return fmt.Errorf("commit %s service[%d] is missing name", c.ID, i)
		}
		if !s.Action.Valid() {
			return fmt.Errorf("commit %s service %q has invalid action %q", c.ID, s.Name, s.Action)
		}
	}
	return nil
}

// Checkpoint pairs a commit with a Virtax machine point.
// Complete is false if the before-capture hook did not seal in time.
type Checkpoint struct {
	ID                 string    `json:"id"`
	CommitID           string    `json:"commitId"`
	MachineID          string    `json:"machineId"`
	PointID            string    `json:"pointId"`
	ParentCheckpointID *string   `json:"parentCheckpointId,omitempty"`
	Complete           bool      `json:"complete"`
	CreatedAt          time.Time `json:"createdAt"`
}

// Validate checks that required checkpoint fields are present.
func (cp Checkpoint) Validate() error {
	if cp.ID == "" {
		return errors.New("checkpoint id is required")
	}
	if cp.CommitID == "" {
		return errors.New("checkpoint commitId is required")
	}
	if cp.MachineID == "" {
		return errors.New("checkpoint machineId is required")
	}
	if cp.PointID == "" {
		return errors.New("checkpoint pointId is required")
	}
	if cp.CreatedAt.IsZero() {
		return fmt.Errorf("checkpoint %s is missing createdAt", cp.ID)
	}
	return nil
}

// ConflictKind enumerates every conflict type the merge planner can report.
type ConflictKind string

const (
	ConflictFile            ConflictKind = "file"
	ConflictPackage         ConflictKind = "package"
	ConflictServicePort     ConflictKind = "service_port"
	ConflictRowUpdate       ConflictKind = "row_update"
	ConflictRowDeleteUpdate ConflictKind = "row_delete_update"
	ConflictRowPKCollision  ConflictKind = "row_pk_collision"
	ConflictMigration       ConflictKind = "migration"
)

// Valid reports whether k is a supported ConflictKind.
func (k ConflictKind) Valid() bool {
	switch k {
	case ConflictFile,
		ConflictPackage,
		ConflictServicePort,
		ConflictRowUpdate,
		ConflictRowDeleteUpdate,
		ConflictRowPKCollision,
		ConflictMigration:
		return true
	default:
		return false
	}
}

// Conflict describes a divergence between fork A and fork B that cannot be merged automatically.
type Conflict struct {
	ID      string       `json:"id"`
	Kind    ConflictKind `json:"kind"`
	Target  string       `json:"target"`
	Base    any          `json:"base,omitempty"`
	A       any          `json:"a,omitempty"`
	B       any          `json:"b,omitempty"`
	Preview string       `json:"preview,omitempty"`
}

// Validate checks that required conflict fields are set.
func (c Conflict) Validate() error {
	if c.ID == "" {
		return errors.New("conflict id is required")
	}
	if !c.Kind.Valid() {
		return fmt.Errorf("conflict %s has invalid kind %q", c.ID, c.Kind)
	}
	if c.Target == "" {
		return fmt.Errorf("conflict %s is missing target", c.ID)
	}
	return nil
}

// MergeAction represents one concrete operation to apply on the merged machine.
type MergeAction struct {
	Kind   string `json:"kind"`
	Target string `json:"target"`
	Value  any    `json:"value,omitempty"`
}

// UntrackedItem describes a real change on a machine that no commit explains.
type UntrackedItem struct {
	MachineID string `json:"machineId"`
	Kind      string `json:"kind"`
	Target    string `json:"target"`
	Detail    string `json:"detail,omitempty"`
}

// MergePlan is the complete output produced by the history service for a merge.
type MergePlan struct {
	BaseCheckpointID  string            `json:"baseCheckpointId"`
	ForkA             string            `json:"forkA"`
	ForkB             string            `json:"forkB"`
	Actions           []MergeAction     `json:"actions"`
	Conflicts         []Conflict        `json:"conflicts"`
	MigrationsInOrder []MigrationChange `json:"migrationsInOrder"`
	ServicesToRestart []string          `json:"servicesToRestart"`
	Untracked         []UntrackedItem   `json:"untracked,omitempty"`
}

// ConflictResolution represents a user or agent choice for resolving a conflict.
type ConflictResolution struct {
	ConflictID string `json:"conflictId"`
	Choice     string `json:"choice"` // "a", "b", "base", or "custom"
	Custom     any    `json:"custom,omitempty"`
}

// Fixture is the envelope format used by JSON sample files in shared/fixtures/.
type Fixture struct {
	Description string            `json:"description"`
	Checkpoints []Checkpoint      `json:"checkpoints"`
	Commits     []Commit          `json:"commits"`
	Blobs       map[string]string `json:"blobs,omitempty"`
	Conflicts   []Conflict        `json:"conflicts,omitempty"`
	Expected    *ExpectedPlan     `json:"expected,omitempty"`
}

// ExpectedPlan captures expected outcomes for fixture-based merge tests.
type ExpectedPlan struct {
	BaseCheckpointID  string   `json:"baseCheckpointId,omitempty"`
	MigrationsInOrder []string `json:"migrationsInOrder,omitempty"`
	ServicesToRestart []string `json:"servicesToRestart,omitempty"`
	ConflictKinds     []string `json:"conflictKinds,omitempty"`
}

// Validate checks every checkpoint, commit, and conflict inside the fixture.
func (f Fixture) Validate() error {
	for _, cp := range f.Checkpoints {
		if err := cp.Validate(); err != nil {
			return err
		}
	}
	for _, c := range f.Commits {
		if err := c.Validate(); err != nil {
			return err
		}
	}
	for _, cf := range f.Conflicts {
		if err := cf.Validate(); err != nil {
			return err
		}
	}
	return nil
}
