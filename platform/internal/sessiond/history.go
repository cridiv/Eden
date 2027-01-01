package sessiond

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/cridiv/Eden/shared"
)

type historyClient struct {
	baseURL string
	http    *http.Client
}

func newHistoryClient(baseURL string) *historyClient {
	return &historyClient{
		baseURL: strings.TrimRight(baseURL, "/"),
		http:    &http.Client{Timeout: 30 * time.Second},
	}
}

func (h *historyClient) PutBlob(ctx context.Context, data []byte) (shared.PutBlobResponse, error) {
	var out shared.PutBlobResponse
	err := h.do(ctx, http.MethodPost, "/v1/blobs", data, "application/octet-stream", &out)
	return out, err
}

func (h *historyClient) CreateCommit(ctx context.Context, commit shared.Commit) error {
	body, err := json.Marshal(shared.CreateCommitRequest{Commit: commit})
	if err != nil {
		return fmt.Errorf("encode commit: %w", err)
	}
	return h.do(ctx, http.MethodPost, "/v1/commits", body, "application/json", nil)
}

func (h *historyClient) CreateCheckpoint(ctx context.Context, cp shared.Checkpoint) error {
	body, err := json.Marshal(shared.CreateCheckpointRequest{Checkpoint: cp})
	if err != nil {
		return fmt.Errorf("encode checkpoint: %w", err)
	}
	return h.do(ctx, http.MethodPost, "/v1/checkpoints", body, "application/json", nil)
}

func (h *historyClient) Lineage(ctx context.Context, machineID string) (shared.LineageResponse, error) {
	var out shared.LineageResponse
	path := "/v1/lineage/" + url.PathEscape(machineID)
	if err := h.do(ctx, http.MethodGet, path, nil, "", &out); err != nil {
		return shared.LineageResponse{}, err
	}
	return out, nil
}

func (h *historyClient) ListCommits(ctx context.Context, machineID string) ([]shared.Commit, error) {
	var out struct {
		Commits []shared.Commit `json:"commits"`
	}
	path := "/v1/commits?machineId=" + url.QueryEscape(machineID)
	if err := h.do(ctx, http.MethodGet, path, nil, "", &out); err != nil {
		return nil, err
	}
	return out.Commits, nil
}

func (h *historyClient) GetCheckpoint(ctx context.Context, checkpointID string) (shared.Checkpoint, error) {
	var out shared.Checkpoint
	path := "/v1/checkpoints/" + url.PathEscape(checkpointID)
	if err := h.do(ctx, http.MethodGet, path, nil, "", &out); err != nil {
		return shared.Checkpoint{}, err
	}
	return out, nil
}

func (h *historyClient) GetBlob(ctx context.Context, sha string) ([]byte, error) {
	if h.baseURL == "" {
		return nil, fmt.Errorf("history URL is not configured")
	}
	path := "/v1/blobs/" + url.PathEscape(sha)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, h.baseURL+path, nil)
	if err != nil {
		return nil, fmt.Errorf("history %s: %w", path, err)
	}
	resp, err := h.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("history %s: %w", path, err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if err != nil {
		return nil, fmt.Errorf("history %s: read response: %w", path, err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var apiErr shared.APIError
		if json.Unmarshal(data, &apiErr) == nil && apiErr.Code != "" {
			return nil, fmt.Errorf("history %s: %w", path, apiErr)
		}
		return nil, fmt.Errorf("history %s: %s", path, resp.Status)
	}
	return data, nil
}

func (h *historyClient) RecordLineage(ctx context.Context, machineID string, parentCheckpointID *string) error {
	body, err := json.Marshal(shared.RecordLineageRequest{MachineID: machineID, ParentCheckpointID: parentCheckpointID})
	if err != nil {
		return fmt.Errorf("encode lineage: %w", err)
	}
	return h.do(ctx, http.MethodPost, "/v1/lineage", body, "application/json", nil)
}

// ResolveSelfMachineID asks the history service to identify this VM via whoIs
// by posting a lineage record with an empty machineId and returning the
// authoritative machineId from the response.
func (h *historyClient) ResolveSelfMachineID(ctx context.Context, parentCheckpointID *string) (string, error) {
	body, err := json.Marshal(shared.RecordLineageRequest{MachineID: "", ParentCheckpointID: parentCheckpointID})
	if err != nil {
		return "", fmt.Errorf("encode lineage: %w", err)
	}
	var out shared.LineageResponse
	if err := h.do(ctx, http.MethodPost, "/v1/lineage", body, "application/json", &out); err != nil {
		return "", err
	}
	id := strings.TrimSpace(out.MachineID)
	if id == "" {
		return "", fmt.Errorf("history /v1/lineage returned empty machineId")
	}
	return id, nil
}

func (h *historyClient) Diff(ctx context.Context, req shared.DiffRequest) (shared.DiffResponse, error) {
	body, err := json.Marshal(req)
	if err != nil {
		return shared.DiffResponse{}, fmt.Errorf("encode diff request: %w", err)
	}
	var out shared.DiffResponse
	if err := h.do(ctx, http.MethodPost, "/v1/diff", body, "application/json", &out); err != nil {
		return shared.DiffResponse{}, err
	}
	return out, nil
}

func (h *historyClient) MergePlan(ctx context.Context, req shared.MergePlanRequest) (shared.MergePlan, error) {
	body, err := json.Marshal(req)
	if err != nil {
		return shared.MergePlan{}, fmt.Errorf("encode merge plan request: %w", err)
	}
	var out shared.MergePlan
	if err := h.do(ctx, http.MethodPost, "/v1/merge/plan", body, "application/json", &out); err != nil {
		return shared.MergePlan{}, err
	}
	return out, nil
}

func (h *historyClient) do(ctx context.Context, method, path string, body []byte, contentType string, out any) error {
	if h.baseURL == "" {
		return fmt.Errorf("history URL is not configured")
	}
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, h.baseURL+path, reader)
	if err != nil {
		return fmt.Errorf("history %s: %w", path, err)
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}

	resp, err := h.http.Do(req)
	if err != nil {
		return fmt.Errorf("history %s: %w", path, err)
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return fmt.Errorf("history %s: read response: %w", path, err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var apiErr shared.APIError
		if json.Unmarshal(data, &apiErr) == nil && apiErr.Code != "" {
			return fmt.Errorf("history %s: %w", path, apiErr)
		}
		return fmt.Errorf("history %s: %s: %s", path, resp.Status, strings.TrimSpace(string(data)))
	}
	if out != nil && len(data) > 0 {
		if err := json.Unmarshal(data, out); err != nil {
			return fmt.Errorf("history %s: decode response: %w", path, err)
		}
	}
	return nil
}
