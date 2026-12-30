// Command eden-history-host runs the Eden history service as a Virtax host
// service: it listens on the address Virtax gives with --listen, reads the
// optional JSON file named by --config, and resolves each HTTP caller's source
// address through the worker's gRPC virtax.cluster.Hosted/WhoIs on --worker.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"

	"eden/history"
	clusterpb "eden/platform/internal/virtax/pb/cluster"
)

type options struct {
	listenAddr string
	configPath string
	workerSock string
}

// hostConfig is the optional JSON content of Virtax's --config file
// (cluster.toml host service `config`). Null or missing is valid.
type hostConfig struct {
	DataDir     string            `json:"dataDir"`
	StaticWhoIs map[string]string `json:"staticWhoIs"`
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		log.Fatalf("eden-history: %v", err)
	}
}

func run(args []string) error {
	opts := parseServiceArgs(args)
	cfg, err := loadHostConfig(opts.configPath)
	if err != nil {
		return err
	}
	dataDir := resolveDataDir(cfg, opts.configPath)
	resolver, closeResolver, err := buildResolver(opts, cfg)
	if err != nil {
		return err
	}
	defer closeResolver()

	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return fmt.Errorf("create data dir %s: %w", dataDir, err)
	}
	db, err := history.OpenDB(filepath.Join(dataDir, "eden.db"))
	if err != nil {
		return fmt.Errorf("open db: %w", err)
	}
	defer db.Close()
	blobs, err := history.NewBlobStore(filepath.Join(dataDir, "blobs"), db)
	if err != nil {
		return fmt.Errorf("init blob store: %w", err)
	}
	planner, err := history.NewPlanner(db, blobs)
	if err != nil {
		return fmt.Errorf("init planner: %w", err)
	}
	handler, err := history.NewServer(
		db,
		blobs,
		resolver,
		history.WithDiffFunc(planner.Diff),
		history.WithMergePlanFunc(planner.PlanMerge),
	)
	if err != nil {
		return fmt.Errorf("init server: %w", err)
	}

	httpSrv := &http.Server{
		Addr:              opts.listenAddr,
		Handler:           logRequests(handler),
		ReadHeaderTimeout: 10 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	go func() {
		log.Printf("listening on %s (data=%s worker=%q)", opts.listenAddr, dataDir, opts.workerSock)
		if err := httpSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("serve: %v", err)
		}
	}()

	<-ctx.Done()
	log.Printf("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := httpSrv.Shutdown(shutdownCtx); err != nil {
		log.Printf("shutdown: %v", err)
	}
	return nil
}

// parseServiceArgs reads the flags Virtax passes to a host service
// (--listen=, --config=, --worker=), accepting both --name=value and
// --name value spellings.
func parseServiceArgs(args []string) options {
	get := func(name string) string {
		for i := 0; i < len(args); i++ {
			arg := args[i]
			for _, prefix := range []string{"--" + name + "=", "-" + name + "="} {
				if strings.HasPrefix(arg, prefix) {
					return strings.TrimPrefix(arg, prefix)
				}
			}
			if arg == "--"+name || arg == "-"+name {
				if i+1 < len(args) {
					return args[i+1]
				}
			}
		}
		return ""
	}
	return options{
		listenAddr: normalizeListen(get("listen")),
		configPath: get("config"),
		workerSock: get("worker"),
	}
}

// normalizeListen turns Virtax's bare address ("169.254.169.254") into a
// listen address on port 80, leaving host:port values unchanged.
func normalizeListen(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		raw = "169.254.169.254"
	}
	if !strings.Contains(raw, ":") {
		raw += ":80"
	}
	return raw
}

func loadHostConfig(path string) (hostConfig, error) {
	if strings.TrimSpace(path) == "" {
		return hostConfig{}, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return hostConfig{}, fmt.Errorf("read config %s: %w", path, err)
	}
	trimmed := strings.TrimSpace(string(data))
	if trimmed == "" || trimmed == "null" {
		return hostConfig{}, nil
	}
	var cfg hostConfig
	if err := json.Unmarshal(data, &cfg); err != nil {
		return hostConfig{}, fmt.Errorf("parse config %s: %w", path, err)
	}
	return cfg, nil
}

func resolveDataDir(cfg hostConfig, configPath string) string {
	if strings.TrimSpace(cfg.DataDir) != "" {
		return cfg.DataDir
	}
	if strings.TrimSpace(configPath) != "" {
		return filepath.Join(filepath.Dir(configPath), "data")
	}
	return "./data"
}

func buildResolver(opts options, cfg hostConfig) (history.IdentityResolver, func(), error) {
	if strings.TrimSpace(opts.workerSock) != "" {
		whois, err := newHostedWhois(opts.workerSock)
		if err != nil {
			return nil, nil, err
		}
		return whois, func() { _ = whois.Close() }, nil
	}
	if len(cfg.StaticWhoIs) > 0 {
		return history.NewStaticResolver(cfg.StaticWhoIs), func() {}, nil
	}
	return nil, nil, errors.New("neither --worker nor config staticWhoIs is set")
}

type hostedWhois struct {
	client clusterpb.HostedClient
	conn   *grpc.ClientConn
}

func newHostedWhois(workerSock string) (*hostedWhois, error) {
	return newHostedWhoisAt("unix://" + workerSock)
}

func newHostedWhoisAt(target string) (*hostedWhois, error) {
	conn, err := grpc.NewClient(target, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, fmt.Errorf("dial worker %s: %w", target, err)
	}
	return &hostedWhois{client: clusterpb.NewHostedClient(conn), conn: conn}, nil
}

func (w *hostedWhois) Close() error { return w.conn.Close() }

// WhoIs asks the worker which machine has sourceIP. A gRPC NOT_FOUND from the
// worker is NoSuchCaller, mapped to history.ErrUnknownCaller.
func (w *hostedWhois) WhoIs(ctx context.Context, sourceIP string) (string, error) {
	callCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	placed, err := w.client.WhoIs(callCtx, &clusterpb.WhoIsRequest{Address: sourceIP})
	if err != nil {
		if status.Code(err) == codes.NotFound {
			return "", fmt.Errorf("%w: %s", history.ErrUnknownCaller, sourceIP)
		}
		return "", fmt.Errorf("worker whois %s: %w", sourceIP, err)
	}
	id := strings.TrimSpace(placed.GetId())
	if id == "" {
		return "", fmt.Errorf("%w: %s", history.ErrUnknownCaller, sourceIP)
	}
	return id, nil
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

func logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		log.Printf("%s %s from %s -> %d", r.Method, r.URL.Path, r.RemoteAddr, rec.status)
	})
}
