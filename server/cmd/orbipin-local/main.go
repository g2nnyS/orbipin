package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"github.com/mattn/go-isatty"
	"github.com/orbipin/orbipin/server/internal/api"
	"github.com/orbipin/orbipin/server/internal/apns"
	"github.com/orbipin/orbipin/server/internal/bus"
	"github.com/orbipin/orbipin/server/internal/core"
	"github.com/orbipin/orbipin/server/internal/runtime"
	"github.com/orbipin/orbipin/server/internal/store"
)

type options struct {
	command    string
	addr       string
	dataDir    string
	publicURL  string
	adminToken string
	allowLAN   string
	apns       apns.Config
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func parseOptions(args []string, stderr io.Writer) (options, error) {
	var o options
	name := "orbipin"
	if len(args) > 0 && (args[0] == "init" || args[0] == "recover") {
		o.command = args[0]
		args = args[1:]
		name += " " + o.command
	}
	flags := flag.NewFlagSet(name, flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.StringVar(&o.addr, "addr", envOr("ORBIPIN_ADDR", "127.0.0.1:8787"), "listen address")
	flags.StringVar(&o.dataDir, "data-dir", envOr("ORBIPIN_DATA_DIR", "./data"), "data directory")
	flags.StringVar(&o.publicURL, "public-url", "", "HTTP(S) base URL reachable by your devices")
	if o.command == "" {
		flags.StringVar(&o.allowLAN, "allow-lan", envOr("ORBIPIN_ALLOW_LAN", ""), "allow script access to exact LAN host:port entries, separated by commas")
		flags.StringVar(&o.apns.KeyPath, "apns-key-file", envOr("ORBIPIN_APNS_KEY_FILE", ""), "APNs .p8 key file")
		flags.StringVar(&o.apns.KeyID, "apns-key-id", envOr("ORBIPIN_APNS_KEY_ID", ""), "APNs key ID")
		flags.StringVar(&o.apns.TeamID, "apns-team-id", envOr("ORBIPIN_APNS_TEAM_ID", ""), "APNs team ID")
		flags.StringVar(&o.apns.Topic, "apns-topic", envOr("ORBIPIN_APNS_TOPIC", ""), "APNs bundle topic")
		flags.StringVar(&o.apns.Environment, "apns-env", envOr("ORBIPIN_APNS_ENV", "sandbox"), "APNs environment: sandbox or production")
		// Read this fallback after parsing so -help never prints a configured secret.
		flags.StringVar(&o.adminToken, "admin-token", "", "initial administrator token for legacy clients")
	}
	flags.Usage = func() {
		fmt.Fprintf(stderr, "Usage: %s [options]\n", name)
		if o.command == "" {
			fmt.Fprintln(stderr, "  orbipin init       Link the first administrator device")
			fmt.Fprintln(stderr, "  orbipin recover    Replace lost administrator access on successful pairing")
		}
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		return o, err
	}
	if flags.NArg() != 0 {
		return o, errors.New("unexpected argument. Run orbipin -help for usage")
	}
	if o.publicURL == "" {
		o.publicURL = os.Getenv("ORBIPIN_PUBLIC_URL")
	}
	if o.command == "" && o.adminToken == "" {
		o.adminToken = os.Getenv("ORBIPIN_ADMIN_TOKEN")
	}
	return o, nil
}

func main() {
	interactive := isatty.IsTerminal(os.Stdin.Fd()) && isatty.IsTerminal(os.Stdout.Fd())
	if err := run(os.Args[1:], console{out: os.Stdout, err: os.Stderr, interactive: interactive}); err != nil && !errors.Is(err, flag.ErrHelp) {
		log.Fatal(err)
	}
}

func run(args []string, c console) error {
	o, err := parseOptions(args, c.err)
	if err != nil {
		return err
	}
	st, err := store.Open(filepath.Join(o.dataDir, "orbipin.db"))
	if err != nil {
		return fmt.Errorf("open store: %w", err)
	}
	defer st.Close()
	if o.command != "" {
		return c.issueLink(st, o, o.command == "recover")
	}
	return serve(st, o, c)
}

func serve(st *store.Store, o options, c console) error {
	apnsClient, err := apns.New(o.apns)
	if err != nil {
		return fmt.Errorf("init APNs: %w", err)
	}
	svc := core.New(st, bus.New(), apnsClient, runtime.New(), o.publicURL)
	if o.allowLAN != "" {
		svc.HTTPClient, err = core.NewFetchClient(o.allowLAN)
		if err != nil {
			return err
		}
	}
	apiSrv, err := api.New(svc)
	if err != nil {
		return fmt.Errorf("init API: %w", err)
	}
	// Never display a setup link for a server that could not actually start.
	listener, err := net.Listen("tcp", o.addr)
	if err != nil {
		return err
	}
	defer listener.Close()
	o.addr = listener.Addr().String()
	if err := c.startup(st, o); err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	var workers sync.WaitGroup
	workers.Go(func() { svc.Run(ctx) })
	workers.Go(func() { svc.RunDelivery(ctx) })

	httpServer := &http.Server{
		Handler:           api.WithLogging(apiSrv.Handler()),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       20 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       75 * time.Second,
		MaxHeaderBytes:    32 << 10,
	}
	log.Printf("OrbiPin server listening on %s", o.addr)
	if apnsClient.Configured() {
		log.Printf("APNs configured (env=%s topic=%s)", apnsClient.Environment(), apnsClient.Topic())
	} else {
		log.Printf("APNs not configured: deliveries will be recorded as skipped")
	}
	exited := make(chan error, 1)
	go func() { exited <- httpServer.Serve(listener) }()
	select {
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		err = httpServer.Shutdown(shutdownCtx)
	case err = <-exited:
		stop()
	}
	workers.Wait()
	log.Printf("OrbiPin server stopped")
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}
