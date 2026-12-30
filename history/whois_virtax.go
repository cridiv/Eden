package history

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strings"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/mem"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/protowire"
)

const virtaxHostedWhoIsMethod = "/virtax.cluster.Hosted/WhoIs"

// rawProtoCodecV2 passes already-encoded protobuf wire bytes through gRPC without requiring generated structs.
type rawProtoCodecV2 struct{}

func (rawProtoCodecV2) Name() string { return "proto" }

func (rawProtoCodecV2) Marshal(v any) (mem.BufferSlice, error) {
	b, ok := v.(*[]byte)
	if !ok {
		return nil, fmt.Errorf("rawProtoCodecV2: expected *[]byte, got %T", v)
	}
	return mem.BufferSlice{mem.SliceBuffer(*b)}, nil
}

func (rawProtoCodecV2) Unmarshal(data mem.BufferSlice, v any) error {
	b, ok := v.(*[]byte)
	if !ok {
		return fmt.Errorf("rawProtoCodecV2: expected *[]byte, got %T", v)
	}
	*b = data.Materialize()
	return nil
}

// VirtaxWhoIsResolver resolves live VM IP addresses by calling Virtax 0.1.22's
// gRPC virtax.cluster.Hosted/WhoIs service over the worker Unix domain socket.
type VirtaxWhoIsResolver struct {
	conn      grpc.ClientConnInterface
	ownedConn *grpc.ClientConn
}

// NewVirtaxWhoIsResolver dials the Virtax worker Unix domain socket passed via --worker.
func NewVirtaxWhoIsResolver(workerSocket string) (*VirtaxWhoIsResolver, error) {
	socketPath := strings.TrimSpace(workerSocket)
	if socketPath == "" {
		return nil, errors.New("virtax worker socket path is required")
	}

	dialer := &net.Dialer{Timeout: 5 * time.Second}
	conn, err := grpc.NewClient(
		"passthrough:///unix://"+socketPath,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) {
			return dialer.DialContext(ctx, "unix", socketPath)
		}),
	)
	if err != nil {
		return nil, fmt.Errorf("dial virtax worker socket %q: %w", socketPath, err)
	}
	return &VirtaxWhoIsResolver{
		conn:      conn,
		ownedConn: conn,
	}, nil
}

// NewVirtaxWhoIsResolverWithConn wraps an existing gRPC connection (useful for unit tests).
func NewVirtaxWhoIsResolverWithConn(conn grpc.ClientConnInterface) (*VirtaxWhoIsResolver, error) {
	if conn == nil {
		return nil, errors.New("grpc client connection is required")
	}
	return &VirtaxWhoIsResolver{conn: conn}, nil
}

// WhoIs calls /virtax.cluster.Hosted/WhoIs with the normalized caller IP and returns Placed.id.
func (r *VirtaxWhoIsResolver) WhoIs(ctx context.Context, sourceIP string) (string, error) {
	if r == nil || r.conn == nil {
		return "", errors.New("virtax whoIs resolver is not initialized")
	}
	ip, err := SourceIP(sourceIP)
	if err != nil {
		return "", err
	}

	reqBytes := encodeWhoIsRequest(ip)
	var respBytes []byte
	err = r.conn.Invoke(ctx, virtaxHostedWhoIsMethod, &reqBytes, &respBytes, grpc.ForceCodecV2(rawProtoCodecV2{}))
	if err != nil {
		lower := strings.ToLower(err.Error())
		if status.Code(err) == codes.NotFound || strings.Contains(lower, "nosuchcaller") || strings.Contains(lower, "no such caller") {
			return "", fmt.Errorf("%w: %s", ErrUnknownCaller, ip)
		}
		return "", fmt.Errorf("virtax Hosted.WhoIs(%s): %w", ip, err)
	}

	id, err := decodePlacedID(respBytes)
	if err != nil {
		return "", fmt.Errorf("decode virtax Placed response for %s: %w", ip, err)
	}
	if id == "" {
		return "", fmt.Errorf("%w: %s", ErrUnknownCaller, ip)
	}
	return id, nil
}

// Close closes the underlying gRPC connection if owned by this resolver.
func (r *VirtaxWhoIsResolver) Close() error {
	if r == nil || r.ownedConn == nil {
		return nil
	}
	return r.ownedConn.Close()
}

// encodeWhoIsRequest encodes virtax.cluster.WhoIsRequest { string address = 1; }.
func encodeWhoIsRequest(address string) []byte {
	var b []byte
	if address != "" {
		b = protowire.AppendTag(b, 1, protowire.BytesType)
		b = protowire.AppendString(b, address)
	}
	return b
}

// decodePlacedID extracts field 1 (string id = 1) from virtax.cluster.Placed,
// safely skipping all other fields.
func decodePlacedID(data []byte) (string, error) {
	var id string
	for len(data) > 0 {
		num, typ, n := protowire.ConsumeTag(data)
		if n < 0 {
			return "", protowire.ParseError(n)
		}
		data = data[n:]

		if num == 1 && typ == protowire.BytesType {
			val, vn := protowire.ConsumeString(data)
			if vn < 0 {
				return "", protowire.ParseError(vn)
			}
			id = strings.TrimSpace(val)
			data = data[vn:]
			continue
		}

		vn := protowire.ConsumeFieldValue(num, typ, data)
		if vn < 0 {
			return "", protowire.ParseError(vn)
		}
		data = data[vn:]
	}
	return id, nil
}
