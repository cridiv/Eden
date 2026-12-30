package main

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"

	"eden/history"
	clusterpb "eden/platform/internal/virtax/pb/cluster"
)

func TestParseServiceArgs(t *testing.T) {
	opts := parseServiceArgs([]string{
		"--listen=169.254.169.254",
		"--config=/var/lib/virtax/services/host/eden-history/config.json",
		"--worker=/var/lib/virtax/services/host/eden-history/worker.sock",
	})
	if opts.listenAddr != "169.254.169.254:80" {
		t.Fatalf("listen = %q", opts.listenAddr)
	}
	if opts.configPath != "/var/lib/virtax/services/host/eden-history/config.json" {
		t.Fatalf("config = %q", opts.configPath)
	}
	if opts.workerSock != "/var/lib/virtax/services/host/eden-history/worker.sock" {
		t.Fatalf("worker = %q", opts.workerSock)
	}

	opts = parseServiceArgs([]string{"--listen", "10.0.0.1:9090", "-config", "/c.json", "--worker=/w.sock"})
	if opts.listenAddr != "10.0.0.1:9090" || opts.configPath != "/c.json" || opts.workerSock != "/w.sock" {
		t.Fatalf("space-form opts = %+v", opts)
	}

	opts = parseServiceArgs(nil)
	if opts.listenAddr != "169.254.169.254:80" || opts.configPath != "" || opts.workerSock != "" {
		t.Fatalf("default opts = %+v", opts)
	}
}

func TestLoadHostConfigAndDataDir(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.json")

	if err := os.WriteFile(cfgPath, []byte("null\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := loadHostConfig(cfgPath)
	if err != nil {
		t.Fatalf("loadHostConfig null: %v", err)
	}
	if cfg.DataDir != "" || len(cfg.StaticWhoIs) != 0 {
		t.Fatalf("null config = %+v", cfg)
	}
	if got := resolveDataDir(cfg, cfgPath); got != filepath.Join(dir, "data") {
		t.Fatalf("default data dir = %q", got)
	}

	if err := os.WriteFile(cfgPath, []byte(`{"dataDir":"/custom/data","staticWhoIs":{"10.64.0.2":"mch_base"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err = loadHostConfig(cfgPath)
	if err != nil {
		t.Fatalf("loadHostConfig: %v", err)
	}
	if cfg.DataDir != "/custom/data" || cfg.StaticWhoIs["10.64.0.2"] != "mch_base" {
		t.Fatalf("config = %+v", cfg)
	}
	if got := resolveDataDir(cfg, cfgPath); got != "/custom/data" {
		t.Fatalf("data dir = %q", got)
	}
}

type fakeHosted struct {
	clusterpb.UnimplementedHostedServer
	machines map[string]string
}

func (f *fakeHosted) WhoIs(_ context.Context, req *clusterpb.WhoIsRequest) (*clusterpb.Placed, error) {
	id, ok := f.machines[req.GetAddress()]
	if !ok {
		return nil, status.Error(codes.NotFound, "NoSuchCaller")
	}
	return &clusterpb.Placed{Id: id}, nil
}

func TestHostedWhoIs(t *testing.T) {
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	grpcServer := grpc.NewServer()
	clusterpb.RegisterHostedServer(grpcServer, &fakeHosted{machines: map[string]string{"10.64.0.2": "mch_base"}})
	go func() { _ = grpcServer.Serve(lis) }()
	defer grpcServer.Stop()

	// The production constructor dials a unix socket; the test dials the same
	// gRPC service over TCP.
	conn, err := grpc.NewClient(lis.Addr().String(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	whois := &hostedWhois{client: clusterpb.NewHostedClient(conn), conn: conn}
	defer whois.Close()

	id, err := whois.WhoIs(context.Background(), "10.64.0.2")
	if err != nil {
		t.Fatalf("WhoIs known: %v", err)
	}
	if id != "mch_base" {
		t.Fatalf("WhoIs id = %q", id)
	}

	_, err = whois.WhoIs(context.Background(), "10.64.0.9")
	if !errors.Is(err, history.ErrUnknownCaller) {
		t.Fatalf("WhoIs unknown err = %v, want ErrUnknownCaller", err)
	}
}
