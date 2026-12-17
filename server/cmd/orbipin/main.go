package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/orbipin/orbipin/server/internal/api"
	"github.com/orbipin/orbipin/server/internal/apns"
	"github.com/orbipin/orbipin/server/internal/bus"
	"github.com/orbipin/orbipin/server/internal/core"
	"github.com/orbipin/orbipin/server/internal/runtime"
	"github.com/orbipin/orbipin/server/internal/store"
)

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func main() {
	addr := flag.String("addr", envOr("ORBIPIN_ADDR", ":8787"), "listen address")
	dataDir := flag.String("data-dir", envOr("ORBIPIN_DATA_DIR", "./data"), "data directory")
	publicURL := flag.String("public-url", envOr("ORBIPIN_PUBLIC_URL", ""), "public base URL used in skill and webhook links")
	apnsKeyFile := flag.String("apns-key-file", envOr("ORBIPIN_APNS_KEY_FILE", ""), "APNs .p8 key file")
	apnsKeyID := flag.String("apns-key-id", envOr("ORBIPIN_APNS_KEY_ID", ""), "APNs key ID")
	apnsTeamID := flag.String("apns-team-id", envOr("ORBIPIN_APNS_TEAM_ID", ""), "APNs team ID")
	apnsTopic := flag.String("apns-topic", envOr("ORBIPIN_APNS_TOPIC", ""), "APNs bundle topic")
	apnsEnv := flag.String("apns-env", envOr("ORBIPIN_APNS_ENV", "sandbox"), "APNs environment: sandbox or production")
	adminToken := flag.String("admin-token", envOr("ORBIPIN_ADMIN_TOKEN", ""), "initial admin token (only used on first start)")
	flag.Parse()

	st, err := store.Open(filepath.Join(*dataDir, "orbipin.db"))
	if err != nil {
		log.Fatalf("open store: %v", err)
	}
	defer st.Close()

	token, created, err := st.EnsureAdminToken(*adminToken)
	if err != nil {
		log.Fatalf("init admin token: %v", err)
	}
	if created {
		tokenFile := filepath.Join(*dataDir, "bootstrap-token")
		if err := os.WriteFile(tokenFile, []byte(token+"\n"), 0o600); err != nil {
			log.Printf("warning: could not write %s: %v", tokenFile, err)
		}
		log.Printf("initial admin token created and saved to %s", tokenFile)
	}

	apnsClient, err := apns.New(apns.Config{
		KeyPath: *apnsKeyFile, KeyID: *apnsKeyID, TeamID: *apnsTeamID, Topic: *apnsTopic, Environment: *apnsEnv,
	})
	if err != nil {
		log.Fatalf("init APNs: %v", err)
	}
	svc := core.New(st, bus.New(), apnsClient, runtime.New(), *publicURL)
	apiSrv, err := api.New(svc)
	if err != nil {
		log.Fatalf("init API: %v", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go svc.Run(ctx)

	httpServer := &http.Server{
		Addr:              *addr,
		Handler:           logRequests(apiSrv.Handler()),
		ReadHeaderTimeout: 10 * time.Second,
	}
	go func() {
		log.Printf("OrbiPin server listening on %s", *addr)
		if apnsClient.Configured() {
			log.Printf("APNs configured (env=%s topic=%s)", apnsClient.Environment(), apnsClient.Topic())
		} else {
			log.Printf("APNs not configured: deliveries will be recorded as skipped")
		}
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("server error: %v", err)
		}
	}()

	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = httpServer.Shutdown(shutdownCtx)
	log.Printf("OrbiPin server stopped")
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(status int) {
	r.status = status
	r.ResponseWriter.WriteHeader(status)
}

func logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: 200}
		next.ServeHTTP(rec, r)
		if r.URL.Path == "/api/v1/ws" {
			return
		}
		log.Printf("%s %s -> %d (%s)", r.Method, r.URL.Path, rec.status, time.Since(start).Round(time.Millisecond))
	})
}
