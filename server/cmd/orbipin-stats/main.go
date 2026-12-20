// Command orbipin-stats writes an operator-only aggregate report to stdout.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/orbipin/orbipin/server/internal/store"
)

func main() {
	yesterday := flag.Bool("yesterday", false, "report the previous complete UTC day instead of a rolling 24 hours")
	flag.Parse()
	if flag.NArg() != 0 {
		flag.Usage()
		os.Exit(2)
	}
	dsn := os.Getenv("ORBIPIN_DATABASE_URL")
	if dsn == "" {
		dsn = "postgres://orbipin@/orbipin?host=/var/run/postgresql&sslmode=disable"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	report, err := store.ReadStats(ctx, dsn, *yesterday)
	cancel()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err = enc.Encode(report); err != nil {
		fmt.Fprintln(os.Stderr, "cannot write report")
		os.Exit(1)
	}
}
