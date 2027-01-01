// Package virtax wraps the Virtax control API (gRPC) used by the eden CLI.
package virtax

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"

	clusterpb "github.com/cridiv/Eden/platform/internal/virtax/pb/cluster"
	diskpb "github.com/cridiv/Eden/platform/internal/virtax/pb/control/disk"
	insidepb "github.com/cridiv/Eden/platform/internal/virtax/pb/control/inside"
	controlmachine "github.com/cridiv/Eden/platform/internal/virtax/pb/control/machine"
	pointpb "github.com/cridiv/Eden/platform/internal/virtax/pb/control/point"
	vxmachine "github.com/cridiv/Eden/platform/internal/virtax/pb/machine"
)

// Config describes how to reach the Virtax control API.
type Config struct {
	// API is VIRTAX_API: host or host:port for plaintext (port 7400 when
	// omitted), or https://host for TLS on port 443.
	API string
	// APIKey is sent as "authorization: Bearer <key>".
	APIKey string
}

// ConfigFromEnv reads VIRTAX_API and VIRTAX_API_KEY.
func ConfigFromEnv() Config {
	return Config{
		API:    strings.TrimSpace(os.Getenv("VIRTAX_API")),
		APIKey: strings.TrimSpace(os.Getenv("VIRTAX_API_KEY")),
	}
}

// Client calls the Virtax control API.
type Client struct {
	conn     *grpc.ClientConn
	machines controlmachine.MachineClient
	points   pointpb.PointClient
	disks    diskpb.DiskClient
	inside   insidepb.InsideClient
}

type bearerCreds struct {
	token string
}

func (b bearerCreds) GetRequestMetadata(context.Context, ...string) (map[string]string, error) {
	return map[string]string{"authorization": "Bearer " + b.token}, nil
}

func (b bearerCreds) RequireTransportSecurity() bool { return false }

// New returns a client for cfg. The connection is established lazily.
func New(cfg Config) (*Client, error) {
	if cfg.API == "" {
		return nil, errors.New("virtax: VIRTAX_API is not set")
	}

	target, secure := endpoint(cfg.API)
	opts := []grpc.DialOption{
		grpc.WithPerRPCCredentials(bearerCreds{token: cfg.APIKey}),
	}
	if secure {
		opts = append(opts, grpc.WithTransportCredentials(credentials.NewTLS(&tls.Config{
			MinVersion: tls.VersionTLS12,
		})))
	} else {
		opts = append(opts, grpc.WithTransportCredentials(insecure.NewCredentials()))
	}

	conn, err := grpc.NewClient(target, opts...)
	if err != nil {
		return nil, fmt.Errorf("virtax: dial %s: %w", target, err)
	}
	return &Client{
		conn:     conn,
		machines: controlmachine.NewMachineClient(conn),
		points:   pointpb.NewPointClient(conn),
		disks:    diskpb.NewDiskClient(conn),
		inside:   insidepb.NewInsideClient(conn),
	}, nil
}

// NewFromEnv returns a client from VIRTAX_API and VIRTAX_API_KEY.
func NewFromEnv() (*Client, error) {
	return New(ConfigFromEnv())
}

func endpoint(api string) (target string, secure bool) {
	api = strings.TrimSpace(api)
	switch {
	case strings.HasPrefix(api, "https://"):
		return strings.TrimPrefix(api, "https://"), true
	case strings.HasPrefix(api, "http://"):
		api = strings.TrimPrefix(api, "http://")
	}
	if !strings.Contains(api, ":") {
		api += ":7400"
	}
	return api, false
}

// Close releases the underlying connection.
func (c *Client) Close() error {
	if c == nil || c.conn == nil {
		return nil
	}
	return c.conn.Close()
}

// ResolveMachine looks a machine up by id, then falls back to matching its name.
func (c *Client) ResolveMachine(ctx context.Context, nameOrID string) (*clusterpb.Placed, error) {
	m, err := c.machines.Get(ctx, &controlmachine.GetRequest{Machine: nameOrID})
	if err == nil {
		return m, nil
	}
	list, lerr := c.machines.List(ctx, &controlmachine.ListRequest{})
	if lerr == nil {
		for _, candidate := range list.GetMachines() {
			if candidate.GetName() == nameOrID || candidate.GetId() == nameOrID {
				return candidate, nil
			}
		}
	}
	return nil, fmt.Errorf("virtax: resolve machine %q: %w", nameOrID, err)
}

// CapturePoint captures a point of machine and returns it (not necessarily ready yet).
func (c *Client) CapturePoint(ctx context.Context, machine, name string) (*vxmachine.Point, error) {
	req := &controlmachine.CaptureRequest{Machine: machine}
	if name != "" {
		req.Described = &vxmachine.Described{Name: &name}
	}
	point, err := c.machines.Capture(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("virtax: capture %s: %w", machine, err)
	}
	return point, nil
}

// WaitPointReady waits until the point is ready or reports why it failed.
func (c *Client) WaitPointReady(ctx context.Context, pointID string) (*vxmachine.Point, error) {
	point, err := c.points.Ready(ctx, &pointpb.ReadyRequest{Point: pointID})
	if err != nil {
		return nil, fmt.Errorf("virtax: point %s ready: %w", pointID, err)
	}
	if point.GetFailed() != "" {
		return point, fmt.Errorf("virtax: point %s failed: %s", pointID, point.GetFailed())
	}
	return point, nil
}

// CopyDisk copies diskID, naming the copy when name is non-empty.
func (c *Client) CopyDisk(ctx context.Context, diskID, name string) (*vxmachine.Disk, error) {
	req := &diskpb.CopyRequest{Disk: diskID}
	if name != "" {
		req.Described = &vxmachine.Described{Name: &name}
	}
	disk, err := c.disks.Copy(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("virtax: copy disk %s: %w", diskID, err)
	}
	return disk, nil
}

// WaitDiskReady waits until the disk is ready or reports why it failed.
func (c *Client) WaitDiskReady(ctx context.Context, diskID string) (*vxmachine.Disk, error) {
	disk, err := c.disks.Ready(ctx, &diskpb.ReadyRequest{Disk: diskID})
	if err != nil {
		return nil, fmt.Errorf("virtax: disk %s ready: %w", diskID, err)
	}
	if disk.GetFailed() != "" {
		return disk, fmt.Errorf("virtax: disk %s failed: %s", diskID, disk.GetFailed())
	}
	return disk, nil
}

// WaitMachine polls until the machine reaches want.
func (c *Client) WaitMachine(ctx context.Context, machineID string, want vxmachine.Phase) (*clusterpb.Placed, error) {
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()

	for {
		m, err := c.machines.Get(ctx, &controlmachine.GetRequest{Machine: machineID})
		if err != nil {
			return nil, fmt.Errorf("virtax: get machine %s: %w", machineID, err)
		}
		if m.GetPhase() == want {
			return m, nil
		}
		select {
		case <-ctx.Done():
			return m, fmt.Errorf("virtax: waiting for machine %s to reach %s (last phase %s): %w", machineID, want, m.GetPhase(), ctx.Err())
		case <-ticker.C:
		}
	}
}

// Fork starts a new machine named name from pointID, copying the point's
// boot and block disks, and recreating its net devices. It waits until the
// fork is running and returns its machine id.
func (c *Client) Fork(ctx context.Context, pointID, name string) (string, error) {
	point, err := c.points.Get(ctx, &pointpb.GetRequest{Point: pointID})
	if err != nil {
		return "", fmt.Errorf("virtax: get point %s: %w", pointID, err)
	}
	if !point.GetReady() {
		point, err = c.WaitPointReady(ctx, pointID)
		if err != nil {
			return "", err
		}
	}

	disksByName := make(map[string]string, len(point.GetDisks()))
	bootDisk := ""
	for _, pd := range point.GetDisks() {
		disksByName[pd.GetName()] = pd.GetDisk()
		if pd.GetName() == "boot" {
			bootDisk = pd.GetDisk()
		}
	}
	if bootDisk == "" && len(point.GetDisks()) == 1 {
		bootDisk = point.GetDisks()[0].GetDisk()
	}
	if bootDisk == "" {
		return "", fmt.Errorf("virtax: point %s has no boot disk", pointID)
	}

	bootCopy, err := c.CopyDisk(ctx, bootDisk, name+"-boot")
	if err != nil {
		return "", err
	}
	if _, err := c.WaitDiskReady(ctx, bootCopy.GetId()); err != nil {
		return "", err
	}

	var devices []*vxmachine.Device
	for _, dev := range point.GetShape().GetDevices() {
		if netDev := dev.GetNet(); netDev != nil {
			devices = append(devices, &vxmachine.Device{
				Kind: &vxmachine.Device_Net{Net: &vxmachine.NetDevice{
					Name:    netDev.GetName(),
					Network: netDev.GetNetwork(),
					Egress:  netDev.GetEgress(),
					Names:   netDev.GetNames(),
				}},
			})
			continue
		}

		blockDev := dev.GetBlock()
		if blockDev == nil || blockDev.GetName() == "boot" {
			continue
		}
		srcDisk := disksByName[blockDev.GetName()]
		if srcDisk == "" {
			return "", fmt.Errorf("virtax: point %s has no disk for block %q", pointID, blockDev.GetName())
		}
		blockCopy, err := c.CopyDisk(ctx, srcDisk, name+"-"+blockDev.GetName())
		if err != nil {
			return "", err
		}
		if _, err := c.WaitDiskReady(ctx, blockCopy.GetId()); err != nil {
			return "", err
		}
		devices = append(devices, &vxmachine.Device{
			Kind: &vxmachine.Device_Block{Block: &vxmachine.BlockDevice{
				Name:    blockDev.GetName(),
				Disk:    blockCopy.GetId(),
				MountAt: blockDev.MountAt,
			}},
		})
	}

	placed, err := c.machines.Create(ctx, &controlmachine.CreateRequest{
		Start: &vxmachine.Start{
			From: &vxmachine.Start_Point{Point: &vxmachine.FromPoint{
				Point: pointID,
				Disk:  bootCopy.GetId(),
			}},
		},
		Described: &vxmachine.Described{Name: &name},
		Devices:   devices,
	})
	if err != nil {
		return "", fmt.Errorf("virtax: create fork %s: %w", name, err)
	}
	if _, err := c.WaitMachine(ctx, placed.GetId(), vxmachine.Phase_PHASE_RUNNING); err != nil {
		return placed.GetId(), err
	}
	return placed.GetId(), nil
}

// CallGuest sends one request to a guest service method through Inside/Call
// and returns the concatenated answer bytes.
func (c *Client) CallGuest(ctx context.Context, machineID, service, method string, payload []byte) ([]byte, error) {
	stream, err := c.inside.Call(ctx)
	if err != nil {
		return nil, fmt.Errorf("virtax: open call stream: %w", err)
	}
	if err := stream.Send(&insidepb.CallRequest{
		Request: &insidepb.CallRequest_Start{Start: &insidepb.CallStart{
			Machine: machineID,
			Service: service,
			Method:  method,
		}},
	}); err != nil {
		return nil, fmt.Errorf("virtax: send call start: %w", err)
	}
	if err := stream.Send(&insidepb.CallRequest{
		Request: &insidepb.CallRequest_Chunk{Chunk: &insidepb.Chunk{Bytes: payload}},
	}); err != nil {
		return nil, fmt.Errorf("virtax: send call payload: %w", err)
	}
	if err := stream.CloseSend(); err != nil {
		return nil, fmt.Errorf("virtax: close call send: %w", err)
	}

	var out []byte
	for {
		chunk, err := stream.Recv()
		if errors.Is(err, io.EOF) {
			return out, nil
		}
		if err != nil {
			return out, fmt.Errorf("virtax: receive call answer: %w", err)
		}
		out = append(out, chunk.GetBytes()...)
	}
}
