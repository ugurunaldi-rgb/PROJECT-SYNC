// Command cloudsync performs one-way incremental sync between object stores.
//
//	cloudsync sync SRC DST [--delete] [--dry-run] [--exclude GLOB]... [--max-delete N]
//	                       [--workers N] [--src-endpoint URL] [--dst-endpoint URL] [-q]
//
// SRC/DST: s3://bucket/prefix, gs://bucket/prefix, az://container/prefix,
// onedrive://me/folder (or onedrive://DRIVE_ID/folder), gdrive://root/folder
// (or gdrive://FOLDER_OR_SHARED_DRIVE_ID/folder), file:///path or a local path.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/ugurunaldi-rgb/project-sync/internal/readahead"
	"github.com/ugurunaldi-rgb/project-sync/jobs"
	"github.com/ugurunaldi-rgb/project-sync/provider"
	"github.com/ugurunaldi-rgb/project-sync/provider/registry"
	"github.com/ugurunaldi-rgb/project-sync/state/pgstate"
	"github.com/ugurunaldi-rgb/project-sync/syncer"
)

const version = "0.1.0"

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	tuneHTTP()
	budget, err := bufferBudget()
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(2)
	}
	readahead.Shared = budget
	os.Exit(run(ctx, os.Args[1:], os.Stdout, os.Stderr, open))
}

type opener func(ctx context.Context, uri, endpoint string) (provider.Provider, error)

// open resolves a sync URI to an adapter (see provider/registry).
var open opener = registry.Open

type multi []string

func (m *multi) String() string     { return strings.Join(*m, ",") }
func (m *multi) Set(v string) error { *m = append(*m, v); return nil }

// parseInterleaved lets flags appear before or after positional args.
func parseInterleaved(fs *flag.FlagSet, args []string) ([]string, error) {
	var pos []string
	for {
		if err := fs.Parse(args); err != nil {
			return nil, err
		}
		args = fs.Args()
		if len(args) == 0 {
			return pos, nil
		}
		pos = append(pos, args[0])
		args = args[1:]
	}
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer, openFn opener) int {
	usage := `usage:
  cloudsync sync SRC DST [flags]                 one run now (cloudsync sync -h for flags)
  cloudsync pair add NAME SRC DST [flags]        store a pair in the state DB (--every 15m to schedule)
  cloudsync pair list                            show pairs and their last result
  cloudsync enqueue NAME [--full]                queue a run of a stored pair
  cloudsync worker [--workers N]                 work the queue (run several; CLOUDSYNC_SECRET_KEY opens stored connections)
  cloudsync serve [--addr :8080]                 REST API + web panel (needs CLOUDSYNC_SECRET_KEY)
  cloudsync user add EMAIL --role admin          panel users (also: user list, user reset-mfa EMAIL)
  cloudsync usage [--month 2026-12]              transferred volume per pair for a month (billing)
  cloudsync notify-test                          send a test notification to CLOUDSYNC_WEBHOOK_URL
pair/enqueue/worker/serve/user/usage need --state or CLOUDSYNC_STATE_URL.`
	if len(args) == 0 {
		fmt.Fprintln(stderr, usage)
		return 2
	}
	switch args[0] {
	case "version", "--version":
		fmt.Fprintln(stdout, "cloudsync", version)
		return 0
	case "pair", "enqueue", "worker", "serve", "user", "usage":
		return runQueue(ctx, args, stdout, stderr, openFn)
	case "notify-test":
		u := os.Getenv("CLOUDSYNC_WEBHOOK_URL")
		if u == "" {
			fmt.Fprintln(stderr, "error: CLOUDSYNC_WEBHOOK_URL is not set")
			return 2
		}
		e := jobs.Event{Event: "test", PairName: "test", Time: time.Now().UTC()}
		if err := jobs.NewNotifier(u).Notify(ctx, e); err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 1
		}
		fmt.Fprintln(stdout, "sent")
		return 0
	case "sync":
	default:
		fmt.Fprintln(stderr, usage)
		return 2
	}

	fs := flag.NewFlagSet("sync", flag.ContinueOnError)
	fs.SetOutput(stderr)
	var exclude multi
	del := fs.Bool("delete", false, "delete destination objects missing in source")
	dry := fs.Bool("dry-run", false, "show what would change, change nothing")
	fs.Var(&exclude, "exclude", "skip keys matching GLOB (repeatable)")
	maxDel := fs.Int("max-delete", -1, "abort if more than N deletes are planned (-1 = no limit)")
	workers := fs.Int("workers", 4, "parallel transfers")
	srcEP := fs.String("src-endpoint", "", "S3-compatible or Azure Blob endpoint URL for the source")
	dstEP := fs.String("dst-endpoint", "", "S3-compatible or Azure Blob endpoint URL for the destination")
	quiet := fs.Bool("q", false, "only print the summary and errors")
	stateURL := fs.String("state", "", "Postgres URL for sync state (default: $CLOUDSYNC_STATE_URL, else a manifest in the destination)")
	full := fs.Bool("full", false, "with --state: list everything instead of using the source delta token")
	pairName := fs.String("pair", "", "sync pair name in the state DB (default: \"SRC -> DST\")")
	pos, err := parseInterleaved(fs, args[1:])
	if err != nil {
		return 2
	}
	if *stateURL == "" {
		// Read the env after parsing so --help never prints the DB password.
		*stateURL = os.Getenv("CLOUDSYNC_STATE_URL")
	}
	if len(pos) != 2 {
		fmt.Fprintln(stderr, usage)
		return 2
	}

	src, err := openFn(ctx, pos[0], *srcEP)
	if err != nil {
		fmt.Fprintln(stderr, "error:", err)
		return 2
	}
	dst, err := openFn(ctx, pos[1], *dstEP)
	if err != nil {
		fmt.Fprintln(stderr, "error:", err)
		return 2
	}

	var state syncer.State
	var cursors syncer.Cursors
	var meter *pgstate.Pair
	if *stateURL != "" {
		db, err := pgstate.Open(ctx, *stateURL)
		if err != nil {
			fmt.Fprintln(stderr, "error: state db:", err)
			return 2
		}
		defer db.Close()
		name := *pairName
		if name == "" {
			name = pos[0] + " -> " + pos[1]
		}
		pair, err := db.Pair(ctx, name, pos[0], pos[1])
		if err != nil {
			fmt.Fprintln(stderr, "error: state db:", err)
			return 2
		}
		unlock, ok, err := pair.TryLock(ctx)
		if err != nil || !ok {
			fmt.Fprintf(stderr, "error: pair %q is already running (%v)\n", name, err)
			return 4
		}
		defer unlock()
		state, cursors, meter = pair, pair, pair
	}

	res, err := syncer.Run(ctx, src, dst, syncer.Options{
		State: state, Cursors: cursors, Full: *full, Delete: *del, DryRun: *dry, Exclude: exclude, MaxDelete: *maxDel, Workers: *workers,
		OnEvent: func(action, key string) {
			if !*quiet || action == "error" {
				fmt.Fprintf(stdout, "%s: %s\n", action, key)
			}
		},
	})
	if meter != nil {
		if uerr := meter.Meter(ctx, res); uerr != nil {
			fmt.Fprintln(stderr, "warning: record usage:", uerr)
		}
	}
	if err != nil {
		fmt.Fprintln(stderr, "error:", err)
		if errors.Is(err, syncer.ErrTooManyDeletes) {
			return 3
		}
		return 1
	}
	p := res.Plan
	if res.DryRun {
		fmt.Fprintf(stdout, "dry run: %d to copy, %d to delete, %d unchanged\n", len(p.Copy), len(p.Delete), len(p.Skip))
	} else {
		if res.Mode == syncer.ModeDelta {
			fmt.Fprintln(stdout, "mode: delta (only source changes since the last run)")
		}
		fmt.Fprintf(stdout, "done: %d copied (%d bytes), %d deleted, %d unchanged, %d errors\n",
			len(res.Copied), res.BytesCopied, len(res.Deleted), len(p.Skip), len(res.Errors))
	}
	for k, e := range res.Errors {
		fmt.Fprintf(stderr, "  %s: %v\n", k, e)
	}
	if !res.OK() {
		return 1
	}
	return 0
}
