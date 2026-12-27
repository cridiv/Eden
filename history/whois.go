package history

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"sync"
	"time"
)

var (
	// ErrUnknownCaller is returned when a caller's source IP cannot be mapped to any tracked machine.
	ErrUnknownCaller = errors.New("unknown caller address")
	// ErrIdentityMismatch is returned when a request claims a machineId that differs from the resolved caller.
	ErrIdentityMismatch = errors.New("caller identity mismatch")
)

// IdentityResolver maps a live VM source IP address to the Virtax machine ID that owns it.
// Because VM IPs can change on restart or fork, callers are always resolved in real time rather than stored.
type IdentityResolver interface {
	WhoIs(ctx context.Context, sourceIP string) (string, error)
}

// SourceIP extracts and normalizes the IP address from an HTTP remoteAddr (e.g. "10.0.0.2:41234" or "[::ffff:10.0.0.2]:41234").
// Bare IP addresses are also accepted.
func SourceIP(remoteAddr string) (string, error) {
	raw := strings.TrimSpace(remoteAddr)
	if raw == "" {
		return "", errors.New("remote address is empty")
	}
	host := raw
	if h, _, err := net.SplitHostPort(raw); err == nil {
		host = h
	}
	addr, err := netip.ParseAddr(host)
	if err != nil {
		return "", fmt.Errorf("invalid IP address %q: %w", raw, err)
	}
	return addr.Unmap().String(), nil
}

// VerifyCaller resolves the real machine ID owning remoteAddr and ensures claimedMachineID does not spoof another machine.
// If claimedMachineID is empty, the resolved machine ID is returned.
func VerifyCaller(ctx context.Context, resolver IdentityResolver, remoteAddr string, claimedMachineID string) (string, error) {
	if resolver == nil {
		return "", errors.New("identity resolver is required")
	}
	ip, err := SourceIP(remoteAddr)
	if err != nil {
		return "", err
	}
	actualID, err := resolver.WhoIs(ctx, ip)
	if err != nil {
		return "", err
	}
	actualID = strings.TrimSpace(actualID)
	if actualID == "" {
		return "", ErrUnknownCaller
	}
	if claimedMachineID != "" && claimedMachineID != actualID {
		return "", fmt.Errorf("%w: caller is %q, claimed %q", ErrIdentityMismatch, actualID, claimedMachineID)
	}
	return actualID, nil
}

// StaticResolver maps source IPs to machine IDs in memory. Intended for unit tests and local development.
type StaticResolver struct {
	mu   sync.RWMutex
	byIP map[string]string
}

// NewStaticResolver creates a StaticResolver preloaded with the given IP-to-machineID entries.
func NewStaticResolver(entries map[string]string) *StaticResolver {
	r := &StaticResolver{byIP: make(map[string]string, len(entries))}
	for k, v := range entries {
		r.Set(k, v)
	}
	return r
}

// Set assigns or updates the machine ID currently associated with ip.
func (r *StaticResolver) Set(ip, machineID string) {
	key := normalizeKey(ip)
	r.mu.Lock()
	defer r.mu.Unlock()
	r.byIP[key] = strings.TrimSpace(machineID)
}

// Delete removes any mapping for ip.
func (r *StaticResolver) Delete(ip string) {
	key := normalizeKey(ip)
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.byIP, key)
}

// WhoIs looks up the machine ID currently mapped to sourceIP.
func (r *StaticResolver) WhoIs(_ context.Context, sourceIP string) (string, error) {
	ip, err := SourceIP(sourceIP)
	if err != nil {
		return "", err
	}
	r.mu.RLock()
	id, ok := r.byIP[ip]
	r.mu.RUnlock()
	if !ok || id == "" {
		return "", fmt.Errorf("%w: %s", ErrUnknownCaller, ip)
	}
	return id, nil
}

func normalizeKey(raw string) string {
	if ip, err := SourceIP(raw); err == nil {
		return ip
	}
	return strings.TrimSpace(raw)
}

// HTTPWhoIsOption configures an HTTPWhoIsResolver.
type HTTPWhoIsOption func(*HTTPWhoIsResolver)

// WithHTTPClient overrides the HTTP client used to query Virtax's whoIs endpoint.
func WithHTTPClient(c *http.Client) HTTPWhoIsOption {
	return func(r *HTTPWhoIsResolver) {
		if c != nil {
			r.client = c
		}
	}
}

// WithAuthToken sets an optional Bearer token sent on whoIs requests.
func WithAuthToken(token string) HTTPWhoIsOption {
	return func(r *HTTPWhoIsResolver) {
		r.authToken = strings.TrimSpace(token)
	}
}

// WithUnixSocket routes whoIs HTTP calls over a local Unix domain socket.
func WithUnixSocket(socketPath string) HTTPWhoIsOption {
	return func(r *HTTPWhoIsResolver) {
		dialer := &net.Dialer{Timeout: 5 * time.Second}
		transport := &http.Transport{
			DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				return dialer.DialContext(ctx, "unix", socketPath)
			},
		}
		r.client = &http.Client{
			Timeout:   5 * time.Second,
			Transport: transport,
		}
	}
}

// HTTPWhoIsResolver queries Virtax's host-service whoIs endpoint to resolve a live VM IP to its machine ID.
// All Virtax-specific whoIs wire details are isolated here so matching Virtax 0.1.22's exact endpoint or
// Unix socket format only requires changing this resolver.
type HTTPWhoIsResolver struct {
	endpoint  string
	authToken string
	client    *http.Client
}

// NewHTTPWhoIsResolver constructs a resolver targeting the given Virtax whoIs HTTP endpoint URL.
func NewHTTPWhoIsResolver(endpoint string, opts ...HTTPWhoIsOption) (*HTTPWhoIsResolver, error) {
	endpoint = strings.TrimSpace(endpoint)
	if endpoint == "" {
		return nil, errors.New("whoIs endpoint is required")
	}
	if _, err := url.Parse(endpoint); err != nil {
		return nil, fmt.Errorf("invalid whoIs endpoint %q: %w", endpoint, err)
	}
	r := &HTTPWhoIsResolver{
		endpoint: endpoint,
		client:   &http.Client{Timeout: 5 * time.Second},
	}
	for _, opt := range opts {
		if opt != nil {
			opt(r)
		}
	}
	return r, nil
}

// WhoIs sends GET <endpoint>?ip=<sourceIP> to Virtax and returns the owning machine ID.
// It accepts either a JSON object containing machineId, machine_id, or id, or a plain-text machine ID.
func (r *HTTPWhoIsResolver) WhoIs(ctx context.Context, sourceIP string) (string, error) {
	ip, err := SourceIP(sourceIP)
	if err != nil {
		return "", err
	}

	u, err := url.Parse(r.endpoint)
	if err != nil {
		return "", fmt.Errorf("parse whoIs endpoint: %w", err)
	}
	q := u.Query()
	q.Set("ip", ip)
	u.RawQuery = q.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return "", fmt.Errorf("build whoIs request: %w", err)
	}
	if r.authToken != "" {
		req.Header.Set("Authorization", "Bearer "+r.authToken)
	}

	resp, err := r.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("call whoIs endpoint: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if err != nil {
		return "", fmt.Errorf("read whoIs response: %w", err)
	}

	if resp.StatusCode == http.StatusNotFound {
		return "", fmt.Errorf("%w: %s", ErrUnknownCaller, ip)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("whoIs lookup failed with %s: %s", resp.Status, strings.TrimSpace(string(body)))
	}

	machineID := parseWhoIsBody(body)
	if machineID == "" {
		return "", fmt.Errorf("%w: empty response for %s", ErrUnknownCaller, ip)
	}
	return machineID, nil
}

func parseWhoIsBody(body []byte) string {
	trimmed := strings.TrimSpace(string(body))
	if trimmed == "" {
		return ""
	}
	if strings.HasPrefix(trimmed, "{") {
		var payload struct {
			MachineID  string `json:"machineId"`
			MachineID2 string `json:"machine_id"`
			ID         string `json:"id"`
		}
		if err := json.Unmarshal([]byte(trimmed), &payload); err == nil {
			for _, candidate := range []string{payload.MachineID, payload.MachineID2, payload.ID} {
				if v := strings.TrimSpace(candidate); v != "" {
					return v
				}
			}
			return ""
		}
	}
	return trimmed
}
