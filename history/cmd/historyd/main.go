package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/netip"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/cridiv/Eden/history"
)

type historydConfig struct {
	Listen      string `json:"listen"`
	Port        int    `json:"port"`
	DataDir     string `json:"dataDir"`
	Worker      string `json:"worker"`
	WhoIsURL    string `json:"whoisUrl"`
	WhoIsSocket string `json:"whoisSocket"`
	WhoIsToken  string `json:"whoisToken"`
	StaticWhoIs string `json:"staticWhois"`
}

func main() {
	listenFlag := flag.String("listen", "", "HTTP listen address (or bare IP when launched by Virtax)")
	configFlag := flag.String("config", os.Getenv("EDEN_CONFIG_FILE"), "optional path to JSON config file")
	workerFlag := flag.String("worker", "", "Virtax worker gRPC Unix socket path (Hosted.WhoIs)")
	dataDirFlag := flag.String("data-dir", "", "directory for SQLite database and blob store")
	whoisURLFlag := flag.String("whois-url", "", "Virtax host-service whoIs HTTP endpoint URL")
	whoisSocketFlag := flag.String("whois-socket", "", "optional Unix socket path for Virtax HTTP whoIs")
	whoisTokenFlag := flag.String("whois-token", "", "optional Bearer token for Virtax HTTP whoIs")
	staticWhoIsFlag := flag.String("static-whois", "", "optional dev/fallback IP=machineId map (comma-separated)")
	flag.Parse()

	explicit := make(map[string]bool)
	flag.Visit(func(f *flag.Flag) {
		explicit[f.Name] = true
	})

	cfg, err := loadConfigFile(*configFlag)
	if err != nil {
		log.Fatalf("historyd: %v", err)
	}

	pick := func(flagName, flagVal, cfgVal, envKey, fallback string) string {
		if explicit[flagName] {
			return strings.TrimSpace(flagVal)
		}
		if v := strings.TrimSpace(cfgVal); v != "" {
			return v
		}
		if envKey != "" {
			if v := strings.TrimSpace(os.Getenv(envKey)); v != "" {
				return v
			}
		}
		return fallback
	}

	defaultPort := cfg.Port
	if defaultPort <= 0 {
		defaultPort = 80
	}

	listenAddr := normalizeListenAddr(
		pick("listen", *listenFlag, cfg.Listen, "EDEN_LISTEN_ADDR", ":8080"),
		defaultPort,
	)
	dataDir := pick("data-dir", *dataDirFlag, cfg.DataDir, "EDEN_DATA_DIR", "./data")
	workerSocket := pick("worker", *workerFlag, cfg.Worker, "VIRTAX_WORKER_SOCKET", "")
	whoisURL := pick("whois-url", *whoisURLFlag, cfg.WhoIsURL, "VIRTAX_WHOIS_URL", "")
	whoisSocket := pick("whois-socket", *whoisSocketFlag, cfg.WhoIsSocket, "VIRTAX_WHOIS_SOCKET", "")
	whoisToken := pick("whois-token", *whoisTokenFlag, cfg.WhoIsToken, "VIRTAX_WHOIS_TOKEN", "")
	staticWhoIs := pick("static-whois", *staticWhoIsFlag, cfg.StaticWhoIs, "EDEN_STATIC_WHOIS", "")

	resolver, resolverCloser, err := buildResolver(workerSocket, whoisURL, whoisSocket, whoisToken, staticWhoIs)
	if err != nil {
		log.Fatalf("historyd: %v", err)
	}
	if resolverCloser != nil {
		defer resolverCloser.Close()
	}

	dbPath := filepath.Join(dataDir, "eden.db")
	db, err := history.OpenDB(dbPath)
	if err != nil {
		log.Fatalf("historyd: open db: %v", err)
	}
	defer db.Close()

	blobsDir := filepath.Join(dataDir, "blobs")
	blobs, err := history.NewBlobStore(blobsDir, db)
	if err != nil {
		log.Fatalf("historyd: init blob store: %v", err)
	}

	planner, err := history.NewPlanner(db, blobs)
	if err != nil {
		log.Fatalf("historyd: init planner: %v", err)
	}

	handler, err := history.NewServer(
		db,
		blobs,
		resolver,
		history.WithDiffFunc(planner.Diff),
		history.WithMergePlanFunc(planner.PlanMerge),
	)
	if err != nil {
		log.Fatalf("historyd: init server: %v", err)
	}

	httpSrv := &http.Server{
		Addr:              listenAddr,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	go func() {
		log.Printf("historyd listening on %s (data=%s)", listenAddr, dataDir)
		if err := httpSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("historyd: serve: %v", err)
		}
	}()

	<-ctx.Done()
	log.Printf("historyd shutting down...")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := httpSrv.Shutdown(shutdownCtx); err != nil {
		log.Printf("historyd: shutdown error: %v", err)
	}
}

func loadConfigFile(path string) (historydConfig, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return historydConfig{}, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return historydConfig{}, fmt.Errorf("read config %q: %w", path, err)
	}
	trimmed := strings.TrimSpace(string(data))
	if trimmed == "" || trimmed == "null" {
		return historydConfig{}, nil
	}
	var cfg historydConfig
	if err := json.Unmarshal([]byte(trimmed), &cfg); err != nil {
		return historydConfig{}, fmt.Errorf("parse config %q: %w", path, err)
	}
	return cfg, nil
}

// normalizeListenAddr appends defaultPort when Virtax passes a bare IP address (e.g. "169.254.169.254").
func normalizeListenAddr(raw string, defaultPort int) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ":8080"
	}
	unbracketed := strings.TrimSuffix(strings.TrimPrefix(trimmed, "["), "]")
	if addr, err := netip.ParseAddr(unbracketed); err == nil {
		port := defaultPort
		if port <= 0 {
			port = 80
		}
		return net.JoinHostPort(addr.String(), strconv.Itoa(port))
	}
	return trimmed
}

func buildResolver(workerSocket, whoisURL, whoisSocket, whoisToken, staticSpec string) (history.IdentityResolver, io.Closer, error) {
	if strings.TrimSpace(staticSpec) != "" {
		if strings.TrimSpace(workerSocket) != "" {
			log.Printf("historyd: staticWhois is configured; overriding --worker (%s)", workerSocket)
		}
		entries, err := parseStaticWhoIs(staticSpec)
		if err != nil {
			return nil, nil, err
		}
		return history.NewStaticResolver(entries), nil, nil
	}
	if strings.TrimSpace(whoisURL) != "" {
		var opts []history.HTTPWhoIsOption
		if strings.TrimSpace(whoisSocket) != "" {
			opts = append(opts, history.WithUnixSocket(whoisSocket))
		}
		if strings.TrimSpace(whoisToken) != "" {
			opts = append(opts, history.WithAuthToken(whoisToken))
		}
		r, err := history.NewHTTPWhoIsResolver(whoisURL, opts...)
		if err != nil {
			return nil, nil, err
		}
		return r, nil, nil
	}
	if strings.TrimSpace(workerSocket) != "" {
		r, err := history.NewVirtaxWhoIsResolver(workerSocket)
		if err != nil {
			return nil, nil, err
		}
		return r, r, nil
	}
	return nil, nil, errors.New("configure --worker (VIRTAX_WORKER_SOCKET), --whois-url (VIRTAX_WHOIS_URL), or --static-whois (EDEN_STATIC_WHOIS)")
}

func parseStaticWhoIs(spec string) (map[string]string, error) {
	out := make(map[string]string)
	for _, pair := range strings.Split(spec, ",") {
		pair = strings.TrimSpace(pair)
		if pair == "" {
			continue
		}
		k, v, ok := strings.Cut(pair, "=")
		if !ok || strings.TrimSpace(k) == "" || strings.TrimSpace(v) == "" {
			return nil, fmt.Errorf("invalid static-whois entry %q (expected ip=machineId)", pair)
		}
		out[strings.TrimSpace(k)] = strings.TrimSpace(v)
	}
	if len(out) == 0 {
		return nil, errors.New("static-whois did not contain any entries")
	}
	return out, nil
}
