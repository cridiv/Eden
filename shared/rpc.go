package shared

// Structured error codes returned by the history service and sessiond.
const (
	ErrCodeUnrelatedMachines    = "UNRELATED_MACHINES"
	ErrCodeIncompleteCheckpoint = "INCOMPLETE_CHECKPOINT"
	ErrCodeUntrackedChanges     = "UNTRACKED_CHANGES"
	ErrCodeIdentityMismatch     = "IDENTITY_MISMATCH"
	ErrCodeNotFound             = "NOT_FOUND"
	ErrCodeInvalidRequest       = "INVALID_REQUEST"
)

// APIError is the standard error envelope for HTTP responses.
type APIError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Details any    `json:"details,omitempty"`
}

func (e APIError) Error() string {
	return e.Code + ": " + e.Message
}

// --- History service HTTP contracts (guest -> host) ---

// PutBlobResponse is returned by POST /v1/blobs.
type PutBlobResponse struct {
	SHA256 string `json:"sha256"`
	Size   int64  `json:"size"`
}

// CreateCommitRequest is sent to POST /v1/commits.
// The history service authenticates MachineID via source IP (whoIs) and rejects mismatches.
type CreateCommitRequest struct {
	Commit Commit `json:"commit"`
}

// CreateCheckpointRequest is sent to POST /v1/checkpoints.
type CreateCheckpointRequest struct {
	Checkpoint Checkpoint `json:"checkpoint"`
}

// RecordLineageRequest is sent to POST /v1/lineage when a fork starts from a point.
type RecordLineageRequest struct {
	MachineID          string  `json:"machineId"`
	ParentCheckpointID *string `json:"parentCheckpointId,omitempty"`
}

// LineageResponse is returned by GET /v1/lineage/{machineId}.
type LineageResponse struct {
	MachineID          string       `json:"machineId"`
	ParentCheckpointID *string      `json:"parentCheckpointId,omitempty"`
	Checkpoints        []Checkpoint `json:"checkpoints"`
}

// DiffRequest is sent to POST /v1/diff.
type DiffRequest struct {
	A string `json:"a"` // checkpoint ID or machine ID
	B string `json:"b"` // checkpoint ID or machine ID
}

// DiffResponse is returned by POST /v1/diff.
type DiffResponse struct {
	BaseCheckpointID string     `json:"baseCheckpointId"`
	OnlyA            ChangeSet  `json:"onlyA"`
	OnlyB            ChangeSet  `json:"onlyB"`
	Conflicts        []Conflict `json:"conflicts"`
}

// MergePlanRequest is sent to POST /v1/merge/plan.
type MergePlanRequest struct {
	ForkA           string               `json:"forkA"`
	ForkB           string               `json:"forkB"`
	Resolutions     []ConflictResolution `json:"resolutions,omitempty"`
	IgnoreUntracked bool                 `json:"ignoreUntracked,omitempty"`
	UntrackedA      []UntrackedItem      `json:"untrackedA,omitempty"`
	UntrackedB      []UntrackedItem      `json:"untrackedB,omitempty"`
}

// --- virtax-sessiond guest service contracts (CLI -> guest) ---

// SessionStatusResponse is returned by sessiond Status.
type SessionStatusResponse struct {
	MachineID          string          `json:"machineId"`
	ParentCheckpointID *string         `json:"parentCheckpointId,omitempty"`
	LastCheckpointID   *string         `json:"lastCheckpointId,omitempty"`
	PendingChanges     ChangeSet       `json:"pendingChanges"`
	Untracked          []UntrackedItem `json:"untracked,omitempty"`
}

// SessionCommitRequest is sent to sessiond Commit.
type SessionCommitRequest struct {
	Actor string `json:"actor"`
	Why   string `json:"why"`
	Ran   string `json:"ran,omitempty"`
}

// SessionSealRequest is sent by the before-capture hook to sessiond Seal.
type SessionSealRequest struct {
	PointID string `json:"pointId"`
	Why     string `json:"why,omitempty"`
}

// SessionSealResponse is returned by sessiond Seal.
type SessionSealResponse struct {
	Checkpoint Checkpoint `json:"checkpoint"`
}

// SessionApplyRequest is sent to sessiond Apply on the merged fork.
type SessionApplyRequest struct {
	Plan MergePlan `json:"plan"`
}

// SessionApplyResponse is returned by sessiond Apply.
type SessionApplyResponse struct {
	Applied           bool     `json:"applied"`
	MigrationsApplied []string `json:"migrationsApplied,omitempty"`
	RestartedServices []string `json:"restartedServices,omitempty"`
	Error             string   `json:"error,omitempty"`
}

// SessionRunTestsRequest is sent to sessiond RunTests.
type SessionRunTestsRequest struct {
	Commands []string `json:"commands,omitempty"`
}

// SessionRunTestsResponse is returned by sessiond RunTests.
type SessionRunTestsResponse struct {
	Status TestStatus `json:"status"`
	Output string     `json:"output"`
}

// SessionCheckpointRequest is sent to sessiond Checkpoint to resolve a
// checkpoint id (such as a merge plan's base checkpoint) to its Virtax point.
type SessionCheckpointRequest struct {
	CheckpointID string `json:"checkpointId"`
}

// SessionCheckpointResponse is returned by sessiond Checkpoint.
// Virtax's Inside/Call hides guest gRPC error messages, so a history error is
// returned in Error (with Code from shared.APIError when available) instead of
// as a gRPC status.
type SessionCheckpointResponse struct {
	Checkpoint Checkpoint `json:"checkpoint"`
	Error      string     `json:"error,omitempty"`
	Code       string     `json:"code,omitempty"`
}

// SessionDiffResponse is returned by sessiond Diff.
// A history error is returned in Error instead of as a gRPC status.
type SessionDiffResponse struct {
	Diff  DiffResponse `json:"diff"`
	Error string       `json:"error,omitempty"`
	Code  string       `json:"code,omitempty"`
}

// SessionMergePlanResponse is returned by sessiond MergePlan.
// A history error (for example UNTRACKED_CHANGES or UNRELATED_MACHINES) is
// returned in Error instead of as a gRPC status.
type SessionMergePlanResponse struct {
	Plan  MergePlan `json:"plan"`
	Error string    `json:"error,omitempty"`
	Code  string    `json:"code,omitempty"`
}

// SessionHistoryRequest is sent to sessiond History so the CLI can read history via a running VM.
type SessionHistoryRequest struct {
	MachineID string `json:"machineId"`
}

// SessionHistoryResponse is returned by sessiond History.
type SessionHistoryResponse struct {
	Commits     []Commit     `json:"commits"`
	Checkpoints []Checkpoint `json:"checkpoints"`
}
