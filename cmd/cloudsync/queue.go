package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"text/tabwriter"
	"time"

	"github.com/ugurunaldi-rgb/project-sync/api"
	"github.com/ugurunaldi-rgb/project-sync/jobs"
	"github.com/ugurunaldi-rgb/project-sync/provider/registry"
	"github.com/ugurunaldi-rgb/project-sync/state/pgstate"
	"github.com/ugurunaldi-rgb/project-sync/web"
)

// runQueue handles the state-DB commands: pair add|list, enqueue, worker.
func runQueue(ctx context.Context, args []string, stdout, stderr io.Writer, openFn opener) int {
	cmd := args[0]
	if cmd == "pair" {
		if len(args) < 2 || (args[1] != "add" && args[1] != "list") {
			fmt.Fprintln(stderr, "usage: cloudsync pair add NAME SRC DST [flags] | cloudsync pair list")
			return 2
		}
		cmd, args = "pair "+args[1], args[1:]
	}
	fs := flag.NewFlagSet(cmd, flag.ContinueOnError)
	fs.SetOutput(stderr)
	stateURL := fs.String("state", os.Getenv("CLOUDSYNC_STATE_URL"), "Postgres URL of the state DB")
	every := fs.Duration("every", 0, "pair add: run automatically at this interval (0 = only when enqueued)")
	del := fs.Bool("delete", false, "pair add: delete destination objects missing in source")
	maxDel := fs.Int("max-delete", -1, "pair add: cancel a run that plans more deletes (-1 = no limit)")
	srcEP := fs.String("src-endpoint", "", "pair add: source endpoint URL")
	dstEP := fs.String("dst-endpoint", "", "pair add: destination endpoint URL")
	disabled := fs.Bool("disabled", false, "pair add: store the pair paused")
	full := fs.Bool("full", false, "enqueue: list everything instead of using the delta token")
	workers := fs.Int("workers", 4, "worker: concurrent pair runs in this process")
	transfers := fs.Int("transfers", 4, "worker: parallel transfers inside one run")
	addr := fs.String("addr", ":8080", "serve: listen address")
	pos, err := parseInterleaved(fs, args[1:])
	if err != nil {
		return 2
	}
	want := map[string]int{"pair add": 3, "pair list": 0, "enqueue": 1, "worker": 0, "serve": 0}[cmd]
	if len(pos) != want {
		fmt.Fprintf(stderr, "%s: expected %d arguments, got %d\n", cmd, want, len(pos))
		return 2
	}
	if *stateURL == "" {
		fmt.Fprintln(stderr, "error: --state or CLOUDSYNC_STATE_URL is required")
		return 2
	}
	db, err := pgstate.Open(ctx, *stateURL)
	if err != nil {
		fmt.Fprintln(stderr, "error: state db:", err)
		return 2
	}
	defer db.Close()

	switch cmd {
	case "pair add":
		for _, uri := range pos[1:] { // syntax only; credentials are checked by the worker
			if err := registry.Validate(uri); err != nil {
				fmt.Fprintln(stderr, "error:", err)
				return 2
			}
		}
		id, err := db.SavePair(ctx, pgstate.PairConfig{Name: pos[0], Src: pos[1], Dst: pos[2], SrcEndpoint: *srcEP,
			DstEndpoint: *dstEP, Delete: *del, MaxDelete: *maxDel, Interval: *every, Enabled: !*disabled})
		if err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 1
		}
		fmt.Fprintf(stdout, "pair %q saved (id %d)\n", pos[0], id)
	case "pair list":
		pairs, err := db.Pairs(ctx)
		if err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 1
		}
		tw := tabwriter.NewWriter(stdout, 0, 0, 2, ' ', 0)
		fmt.Fprintln(tw, "NAME\tSRC\tDST\tEVERY\tLAST SYNC\tSTATUS")
		for _, p := range pairs {
			last, every := "-", "manual"
			if p.LastSynced != nil {
				last = p.LastSynced.Local().Format(time.DateTime)
			}
			if p.Interval > 0 {
				every = p.Interval.String()
			}
			status := p.LastStatus
			if !p.Enabled {
				status = "paused " + status
			}
			if p.LastError != "" {
				status += ": " + p.LastError
			}
			fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\n", p.Name, p.Src, p.Dst, every, last, status)
		}
		tw.Flush()
	case "enqueue":
		if err := jobs.Migrate(ctx, db); err != nil {
			fmt.Fprintln(stderr, "error: queue schema:", err)
			return 1
		}
		p, err := db.PairByName(ctx, pos[0])
		if err != nil {
			fmt.Fprintf(stderr, "error: %s: %v\n", pos[0], err)
			return 2
		}
		dup, err := jobs.Enqueue(ctx, db, p.ID, *full)
		if err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 1
		}
		if dup {
			fmt.Fprintf(stdout, "pair %q already queued or running\n", pos[0])
		} else {
			fmt.Fprintf(stdout, "pair %q queued\n", pos[0])
		}
	case "serve":
		token := os.Getenv("CLOUDSYNC_API_TOKEN")
		if len(token) < 16 {
			fmt.Fprintln(stderr, "error: set CLOUDSYNC_API_TOKEN (at least 16 characters)")
			return 2
		}
		if err := jobs.Migrate(ctx, db); err != nil {
			fmt.Fprintln(stderr, "error: queue schema:", err)
			return 1
		}
		panel := web.Panel()
		srv := &api.Server{DB: db, Token: token, Validate: registry.Validate, Panel: panel}
		note := ""
		if panel == nil {
			note = " (panel not built: run npm run build in web/)"
		}
		fmt.Fprintf(stdout, "serving API and panel on %s%s\n", *addr, note)
		if err := srv.Serve(ctx, *addr); err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 1
		}
	case "worker":
		if err := jobs.Migrate(ctx, db); err != nil {
			fmt.Fprintln(stderr, "error: queue schema:", err)
			return 1
		}
		client, err := jobs.NewClient(db, jobs.Opener(openFn), jobs.Config{Workers: *workers, Transfers: *transfers})
		if err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 1
		}
		if err := client.Start(ctx); err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 1
		}
		fmt.Fprintf(stdout, "worker started (%d concurrent pairs); Ctrl-C to stop\n", *workers)
		<-ctx.Done()
		stopCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if err := client.Stop(stopCtx); err != nil {
			fmt.Fprintln(stderr, "error: stop:", err)
			return 1
		}
	}
	return 0
}
