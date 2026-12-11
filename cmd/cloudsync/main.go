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
	"net/url"
	"os"
	"os/signal"
	"strings"

	"github.com/ugurunaldi-rgb/project-sync/provider"
	"github.com/ugurunaldi-rgb/project-sync/provider/azblob"
	"github.com/ugurunaldi-rgb/project-sync/provider/gcs"
	"github.com/ugurunaldi-rgb/project-sync/provider/gdrive"
	"github.com/ugurunaldi-rgb/project-sync/provider/local"
	"github.com/ugurunaldi-rgb/project-sync/provider/onedrive"
	s3p "github.com/ugurunaldi-rgb/project-sync/provider/s3"
	"github.com/ugurunaldi-rgb/project-sync/state/pgstate"
	"github.com/ugurunaldi-rgb/project-sync/syncer"
)

const version = "0.1.0"

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	os.Exit(run(ctx, os.Args[1:], os.Stdout, os.Stderr, open))
}

type opener func(ctx context.Context, uri, endpoint string) (provider.Provider, error)

func open(ctx context.Context, uri, endpoint string) (provider.Provider, error) {
	u, err := url.Parse(uri)
	if err != nil || len(u.Scheme) <= 1 { // plain path (incl. Windows drive letters)
		return local.New(uri)
	}
	switch u.Scheme {
	case "file":
		return local.New(u.Path)
	}
	if u.Host == "" {
		return nil, fmt.Errorf("missing bucket in %q", uri)
	}
	switch u.Scheme {
	case "s3":
		return s3p.Open(ctx, u.Host, u.Path, endpoint)
	case "gs":
		return gcs.Open(ctx, u.Host, u.Path)
	case "az":
		return azblob.Open(u.Host, u.Path, endpoint)
	case "gdrive":
		return gdrive.Open(ctx, u.Host, u.Path)
	case "onedrive":
		return onedrive.Open(u.Host, u.Path, endpoint)
	}
	return nil, fmt.Errorf("unsupported scheme %q", u.Scheme)
}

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
	usage := "usage: cloudsync sync SRC DST [flags]  (cloudsync sync -h for flags)"
	if len(args) == 0 {
		fmt.Fprintln(stderr, usage)
		return 2
	}
	switch args[0] {
	case "version", "--version":
		fmt.Fprintln(stdout, "cloudsync", version)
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
	stateURL := fs.String("state", os.Getenv("CLOUDSYNC_STATE_URL"), "Postgres URL for sync state (default: manifest in the destination)")
	full := fs.Bool("full", false, "with --state: list everything instead of using the source delta token")
	pairName := fs.String("pair", "", "sync pair name in the state DB (default: \"SRC -> DST\")")
	pos, err := parseInterleaved(fs, args[1:])
	if err != nil {
		return 2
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
		state, cursors = pair, pair
	}

	res, err := syncer.Run(ctx, src, dst, syncer.Options{
		State: state, Cursors: cursors, Full: *full, Delete: *del, DryRun: *dry, Exclude: exclude, MaxDelete: *maxDel, Workers: *workers,
		OnEvent: func(action, key string) {
			if !*quiet || action == "error" {
				fmt.Fprintf(stdout, "%s: %s\n", action, key)
			}
		},
	})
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
