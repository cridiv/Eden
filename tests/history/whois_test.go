package history_test

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/mem"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
	"google.golang.org/protobuf/encoding/protowire"

	"github.com/cridiv/Eden/history"
)

func TestSourceIP(t *testing.T) {
	cases := []struct {
		input string
		want  string
		ok    bool
	}{
		{input: "10.0.0.2:41234", want: "10.0.0.2", ok: true},
		{input: "[::1]:8080", want: "::1", ok: true},
		{input: "[::ffff:10.0.0.5]:1234", want: "10.0.0.5", ok: true},
		{input: "10.0.0.9", want: "10.0.0.9", ok: true},
		{input: "2001:db8::1", want: "2001:db8::1", ok: true},
		{input: "", ok: false},
		{input: "not-an-ip", ok: false},
		{input: "999.999.999.999:80", ok: false},
	}

	for _, tc := range cases {
		t.Run(tc.input, func(t *testing.T) {
			got, err := history.SourceIP(tc.input)
			if tc.ok {
				if err != nil {
					t.Fatalf("SourceIP(%q) unexpected error: %v", tc.input, err)
				}
				if got != tc.want {
					t.Fatalf("SourceIP(%q) = %q, want %q", tc.input, got, tc.want)
				}
			} else if err == nil {
				t.Fatalf("SourceIP(%q) expected error, got %q", tc.input, got)
			}
		})
	}
}

func TestStaticResolverAndVerifyCaller(t *testing.T) {
	ctx := context.Background()
	resolver := history.NewStaticResolver(map[string]string{
		"10.0.0.1": "vm-base",
		"10.0.0.2": "vm-agent-a",
	})

	// Matching claimed ID succeeds.
	id, err := history.VerifyCaller(ctx, resolver, "10.0.0.2:55001", "vm-agent-a")
	if err != nil {
		t.Fatalf("VerifyCaller matching: %v", err)
	}
	if id != "vm-agent-a" {
		t.Fatalf("got %q, want vm-agent-a", id)
	}

	// Empty claimed ID returns the resolved ID.
	id, err = history.VerifyCaller(ctx, resolver, "10.0.0.1:12345", "")
	if err != nil {
		t.Fatalf("VerifyCaller empty claim: %v", err)
	}
	if id != "vm-base" {
		t.Fatalf("got %q, want vm-base", id)
	}

	// Fork A pretending to be Base is rejected.
	if _, err := history.VerifyCaller(ctx, resolver, "10.0.0.2:55002", "vm-base"); !errors.Is(err, history.ErrIdentityMismatch) {
		t.Fatalf("expected ErrIdentityMismatch, got %v", err)
	}

	// Unknown IP is rejected.
	if _, err := history.VerifyCaller(ctx, resolver, "10.0.0.99:9000", "vm-agent-a"); !errors.Is(err, history.ErrUnknownCaller) {
		t.Fatalf("expected ErrUnknownCaller, got %v", err)
	}

	// Dynamic IP reassignment takes effect immediately.
	resolver.Delete("10.0.0.2")
	resolver.Set("10.0.0.42", "vm-agent-a")

	if _, err := history.VerifyCaller(ctx, resolver, "10.0.0.2:55001", "vm-agent-a"); !errors.Is(err, history.ErrUnknownCaller) {
		t.Fatalf("old IP should now be unknown, got %v", err)
	}
	id, err = history.VerifyCaller(ctx, resolver, "10.0.0.42:55001", "vm-agent-a")
	if err != nil || id != "vm-agent-a" {
		t.Fatalf("new IP should resolve to vm-agent-a: id=%q err=%v", id, err)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestHTTPWhoIsResolver(t *testing.T) {
	ctx := context.Background()
	var gotAuth string
	var gotMethod string

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotAuth = r.Header.Get("Authorization")
		ip := r.URL.Query().Get("ip")
		switch ip {
		case "10.0.0.1":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"machineId":"mch_a"}`))
		case "10.0.0.2":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"machine_id":"mch_b"}`))
		case "10.0.0.3":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":"mch_c"}`))
		case "10.0.0.4":
			_, _ = w.Write([]byte("mch_d\n"))
		case "10.0.0.5":
			w.WriteHeader(http.StatusOK)
		case "10.0.0.6":
			http.Error(w, "boom", http.StatusInternalServerError)
		default:
			http.NotFound(w, r)
		}
	})

	client := &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			return rec.Result(), nil
		}),
	}

	resolver, err := history.NewHTTPWhoIsResolver(
		"http://virtax.local/whois",
		history.WithHTTPClient(client),
		history.WithAuthToken("secret-token"),
	)
	if err != nil {
		t.Fatalf("NewHTTPWhoIsResolver: %v", err)
	}

	cases := []struct {
		ip   string
		want string
	}{
		{"10.0.0.1:4000", "mch_a"},
		{"10.0.0.2:4001", "mch_b"},
		{"[::ffff:10.0.0.3]:4002", "mch_c"},
		{"10.0.0.4", "mch_d"},
	}
	for _, tc := range cases {
		got, err := resolver.WhoIs(ctx, tc.ip)
		if err != nil {
			t.Fatalf("WhoIs(%q): %v", tc.ip, err)
		}
		if got != tc.want {
			t.Fatalf("WhoIs(%q) = %q, want %q", tc.ip, got, tc.want)
		}
		if gotMethod != http.MethodGet {
			t.Fatalf("expected GET method, got %q", gotMethod)
		}
		if gotAuth != "Bearer secret-token" {
			t.Fatalf("expected Authorization header, got %q", gotAuth)
		}
	}

	// Empty response -> ErrUnknownCaller.
	if _, err := resolver.WhoIs(ctx, "10.0.0.5"); !errors.Is(err, history.ErrUnknownCaller) {
		t.Fatalf("empty body expected ErrUnknownCaller, got %v", err)
	}
	// 500 error -> non-nil error.
	if _, err := resolver.WhoIs(ctx, "10.0.0.6"); err == nil {
		t.Fatal("500 response expected error, got nil")
	}
	// 404 -> ErrUnknownCaller.
	if _, err := resolver.WhoIs(ctx, "10.0.0.99"); !errors.Is(err, history.ErrUnknownCaller) {
		t.Fatalf("404 expected ErrUnknownCaller, got %v", err)
	}

	// VerifyCaller end-to-end with HTTPWhoIsResolver.
	id, err := history.VerifyCaller(ctx, resolver, "10.0.0.1:9999", "mch_a")
	if err != nil || id != "mch_a" {
		t.Fatalf("VerifyCaller expected mch_a, got id=%q err=%v", id, err)
	}
	if _, err := history.VerifyCaller(ctx, resolver, "10.0.0.1:9999", "mch_b"); !errors.Is(err, history.ErrIdentityMismatch) {
		t.Fatalf("VerifyCaller spoof expected ErrIdentityMismatch, got %v", err)
	}
}

type testRawProtoCodecV2 struct{}

func (testRawProtoCodecV2) Name() string { return "proto" }

func (testRawProtoCodecV2) Marshal(v any) (mem.BufferSlice, error) {
	b := v.(*[]byte)
	return mem.BufferSlice{mem.SliceBuffer(*b)}, nil
}

func (testRawProtoCodecV2) Unmarshal(data mem.BufferSlice, v any) error {
	b := v.(*[]byte)
	*b = data.Materialize()
	return nil
}

func decodeTestWhoIsAddress(data []byte) (string, error) {
	var addr string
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
			addr = val
			data = data[vn:]
			continue
		}
		vn := protowire.ConsumeFieldValue(num, typ, data)
		if vn < 0 {
			return "", protowire.ParseError(vn)
		}
		data = data[vn:]
	}
	return addr, nil
}

func encodeTestPlaced(id, name string) []byte {
	var b []byte
	if id != "" {
		b = protowire.AppendTag(b, 1, protowire.BytesType)
		b = protowire.AppendString(b, id)
	}
	// Field 10 in virtax.cluster.Placed is string name = 10.
	if name != "" {
		b = protowire.AppendTag(b, 10, protowire.BytesType)
		b = protowire.AppendString(b, name)
	}
	return b
}

func TestVirtaxWhoIsResolver(t *testing.T) {
	lis := bufconn.Listen(1 << 20)
	t.Cleanup(func() { _ = lis.Close() })

	type hostedServer interface{}
	var whoIsHandler = func(srv any, ctx context.Context, dec func(any) error, _ grpc.UnaryServerInterceptor) (any, error) {
		var reqBytes []byte
		if err := dec(&reqBytes); err != nil {
			return nil, err
		}
		addr, err := decodeTestWhoIsAddress(reqBytes)
		if err != nil {
			return nil, status.Errorf(codes.InvalidArgument, "decode: %v", err)
		}
		switch addr {
		case "10.0.0.10":
			out := encodeTestPlaced("mch_virtax_1", "agent-a")
			return &out, nil
		case "10.0.0.50":
			return nil, status.Error(codes.Unavailable, "worker busy")
		default:
			return nil, status.Error(codes.NotFound, "NoSuchCaller")
		}
	}

	grpcSrv := grpc.NewServer(grpc.ForceServerCodecV2(testRawProtoCodecV2{}))
	grpcSrv.RegisterService(&grpc.ServiceDesc{
		ServiceName: "virtax.cluster.Hosted",
		HandlerType: (*hostedServer)(nil),
		Methods: []grpc.MethodDesc{
			{MethodName: "WhoIs", Handler: whoIsHandler},
		},
	}, struct{}{})

	go func() { _ = grpcSrv.Serve(lis) }()
	t.Cleanup(grpcSrv.Stop)

	conn, err := grpc.NewClient(
		"passthrough:///bufconn",
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) {
			return lis.DialContext(ctx)
		}),
	)
	if err != nil {
		t.Fatalf("grpc.NewClient: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	resolver, err := history.NewVirtaxWhoIsResolverWithConn(conn)
	if err != nil {
		t.Fatalf("NewVirtaxWhoIsResolverWithConn: %v", err)
	}

	ctx := context.Background()

	// Known IPv4 (with port) and IPv4-mapped IPv6 resolve to mch_virtax_1 (extra fields ignored).
	for _, raw := range []string{"10.0.0.10:54321", "[::ffff:10.0.0.10]:54321"} {
		got, err := resolver.WhoIs(ctx, raw)
		if err != nil {
			t.Fatalf("WhoIs(%q) unexpected error: %v", raw, err)
		}
		if got != "mch_virtax_1" {
			t.Fatalf("WhoIs(%q) = %q, want mch_virtax_1", raw, got)
		}
	}

	// Unknown IP -> ErrUnknownCaller.
	if _, err := resolver.WhoIs(ctx, "10.0.0.99:4000"); !errors.Is(err, history.ErrUnknownCaller) {
		t.Fatalf("unknown IP expected ErrUnknownCaller, got %v", err)
	}

	// Unavailable -> non-nil error that is NOT ErrUnknownCaller.
	if _, err := resolver.WhoIs(ctx, "10.0.0.50:4000"); err == nil || errors.Is(err, history.ErrUnknownCaller) {
		t.Fatalf("unavailable expected transport error (not ErrUnknownCaller), got %v", err)
	}

	// End-to-end VerifyCaller matching vs spoofed claim.
	id, err := history.VerifyCaller(ctx, resolver, "10.0.0.10:54321", "mch_virtax_1")
	if err != nil || id != "mch_virtax_1" {
		t.Fatalf("VerifyCaller expected mch_virtax_1, got id=%q err=%v", id, err)
	}
	if _, err := history.VerifyCaller(ctx, resolver, "10.0.0.10:54321", "mch_other"); !errors.Is(err, history.ErrIdentityMismatch) {
		t.Fatalf("VerifyCaller spoof expected ErrIdentityMismatch, got %v", err)
	}
}
