package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"eden/history"
)

func main() {
	listenAddr := flag.String("listen", envOrDefault("EDEN_LISTEN_ADDR", ":8080"), "HTTP listen address")
	dataDir := flag.String("data-dir", envOrDefault("EDEN_DATA_DIR", "./data"), "directory for SQLite database and blob store")
	whoisURL := flag.String("whois-url", os.Getenv("VIRTAX_WHOIS_URL"), "Virtax host-service whoIs HTTP endpoint URL")
	whoisSocket := flag.String("whois-socket", os.Getenv("VIRTAX_WHOIS_SOCKET"), "optional Unix socket path for Virtax whoIs")
	whoisToken := flag.String("whois-token", os.Getenv("VIRTAX_WHOIS_TOKEN"), "optional Bearer token for Virtax whoIs")
	staticWhoIs := flag.String("static-whois", os.Getenv("EDEN_STATIC_WHOIS"), "optional dev-only IP=machineId map (comma-separated)")
	flag.Parse()

	resolver, err := buildResolver(*whoisURL, *whoisSocket, *whoisToken, *staticWhoIs)
	if err != nil {
		log.Fatalf("historyd: %v", err)
	}

	dbPath := filepath.Join(*dataDir, "eden.db")
	db, err := history.OpenDB(dbPath)
	if err != nil {
		log.Fatalf("historyd: open db: %v", err)
	}
	defer db.Close()

	blobsDir := filepath.Join(*dataDir, "blobs")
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
		Addr:              *listenAddr,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	go func() {
		log.Printf("historyd listening on %s (data=%s)", *listenAddr, *dataDir)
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

func buildResolver(whoisURL, whoisSocket, whoisToken, staticSpec string) (history.IdentityResolver, error) {
	if strings.TrimSpace(whoisURL) != "" {
		var opts []history.HTTPWhoIsOption
		if strings.TrimSpace(whoisSocket) != "" {
			opts = append(opts, history.WithUnixSocket(whoisSocket))
		}
		if strings.TrimSpace(whoisToken) != "" {
			opts = append(opts, history.WithAuthToken(whoisToken))
		}
		return history.NewHTTPWhoIsResolver(whoisURL, opts...)
	}
	if strings.TrimSpace(staticSpec) != "" {
		entries, err := parseStaticWhoIs(staticSpec)
		if err != nil {
			return nil, err
		}
		return history.NewStaticResolver(entries), nil
	}
	return nil, errors.New("configure either -whois-url (VIRTAX_WHOIS_URL) or -static-whois (EDEN_STATIC_WHOIS)")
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

func envOrDefault(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}
