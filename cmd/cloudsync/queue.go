package main

import (
	"bufio"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/ugurunaldi-rgb/project-sync/api"
	"github.com/ugurunaldi-rgb/project-sync/auth"
	"github.com/ugurunaldi-rgb/project-sync/connections"
	"github.com/ugurunaldi-rgb/project-sync/internal/mailer"
	"github.com/ugurunaldi-rgb/project-sync/jobs"
	"github.com/ugurunaldi-rgb/project-sync/provider/registry"
	"github.com/ugurunaldi-rgb/project-sync/schedule"
	"github.com/ugurunaldi-rgb/project-sync/state/pgstate"
	"github.com/ugurunaldi-rgb/project-sync/syncer"
	"github.com/ugurunaldi-rgb/project-sync/transfer"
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
	if cmd == "user" {
		if len(args) < 2 || (args[1] != "add" && args[1] != "list" && args[1] != "reset-mfa" && args[1] != "staff") {
			fmt.Fprintln(stderr, "usage: cloudsync user add EMAIL --role admin|operator|viewer | user list | user reset-mfa EMAIL | user staff EMAIL owner|admin|operator|none")
			return 2
		}
		cmd, args = "user "+args[1], args[1:]
	}
	fs := flag.NewFlagSet(cmd, flag.ContinueOnError)
	fs.SetOutput(stderr)
	stateURL := fs.String("state", "", "Postgres URL of the state DB (default: $CLOUDSYNC_STATE_URL)")
	every := fs.Duration("every", 0, "pair add: run automatically at this interval (0 = only when enqueued)")
	del := fs.Bool("delete", false, "pair add: delete destination objects missing in source")
	maxDel := fs.Int("max-delete", -1, "pair add: cancel a run that plans more deletes (-1 = no limit)")
	srcEP := fs.String("src-endpoint", "", "pair add: source endpoint URL")
	dstEP := fs.String("dst-endpoint", "", "pair add: destination endpoint URL")
	disabled := fs.Bool("disabled", false, "pair add: store the pair paused")
	mode := fs.String("mode", "mirror", "pair add: mirror (one way) or bisync (both ways)")
	policy := fs.String("conflict", "", "pair add: bisync conflict policy (last_writer_wins, source_wins, target_wins, keep_both)")
	cronExpr := fs.String("cron", "", `pair add: cron schedule instead of --every, e.g. "CRON_TZ=Europe/Istanbul 0 2 * * *"`)
	full := fs.Bool("full", false, "enqueue: list everything instead of using the delta token")
	workers := fs.Int("workers", 4, "worker: concurrent pair runs in this process")
	transfers := fs.Int("transfers", 8, "worker: parallel transfers inside one run (at most 4 of big files)")
	addr := fs.String("addr", ":8080", "serve: listen address")
	insecure := fs.Bool("insecure-http", false, "serve: allow session cookies over plain HTTP (local development only)")
	role := fs.String("role", "viewer", "user add: admin, operator or viewer")
	month := fs.String("month", "", "usage: month as YYYY-MM (default: current, UTC)")
	pos, err := parseInterleaved(fs, args[1:])
	if err != nil {
		return 2
	}
	if *stateURL == "" {
		// Read the env after parsing so --help never prints the DB password.
		*stateURL = os.Getenv("CLOUDSYNC_STATE_URL")
	}
	want := map[string]int{"pair add": 3, "pair list": 0, "enqueue": 1, "worker": 0, "serve": 0, "user add": 1, "user list": 0, "user reset-mfa": 1, "user staff": 2, "usage": 0}[cmd]
	if len(pos) != want {
		fmt.Fprintf(stderr, "%s: expected %d arguments, got %d\n", cmd, want, len(pos))
		return 2
	}
	if *stateURL == "" {
		fmt.Fprintln(stderr, "error: --state or CLOUDSYNC_STATE_URL is required")
		return 2
	}
	freeBytes, err := pgstate.FreeBytesFromEnv()
	if err != nil {
		fmt.Fprintln(stderr, "error:", err)
		return 2
	}
	db, err := pgstate.Open(ctx, *stateURL)
	if err != nil {
		fmt.Fprintln(stderr, "error: state db:", err)
		return 2
	}
	defer db.Close()
	db.FreeBytes = freeBytes

	switch cmd {
	case "pair add":
		for _, uri := range pos[1:] { // syntax only; credentials are checked by the worker
			if err := registry.Validate(uri); err != nil {
				fmt.Fprintln(stderr, "error:", err)
				return 2
			}
		}
		if (*mode != pgstate.ModeMirror && *mode != pgstate.ModeBisync) || !syncer.ValidPolicy(*policy) {
			fmt.Fprintln(stderr, "error: --mode mirror|bisync, --conflict last_writer_wins|source_wins|target_wins|keep_both")
			return 2
		}
		if *cronExpr != "" {
			if _, err := schedule.Parse(*cronExpr); err != nil || *every != 0 {
				fmt.Fprintln(stderr, "error: --cron:", cmp.Or(err, errors.New("use --cron or --every, not both")))
				return 2
			}
		} else if *every != 0 && *every < schedule.MinGap {
			fmt.Fprintln(stderr, "error: --every must be at least", schedule.MinGap)
			return 2
		}
		id, err := db.SavePair(ctx, pgstate.PairConfig{Name: pos[0], Cron: *cronExpr, Src: pos[1], Dst: pos[2], SrcEndpoint: *srcEP,
			DstEndpoint: *dstEP, Delete: *del, MaxDelete: *maxDel, Interval: *every, Enabled: !*disabled,
			Mode: *mode, ConflictPolicy: *policy})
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
			if p.Cron != "" {
				every = "cron " + p.Cron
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
	case "usage":
		m := time.Now()
		if *month != "" {
			if m, err = time.Parse("2006-01", *month); err != nil {
				fmt.Fprintln(stderr, "error: --month must be YYYY-MM")
				return 2
			}
		}
		total, per, err := db.MonthlyUsage(ctx, m)
		if err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 1
		}
		tw := tabwriter.NewWriter(stdout, 0, 0, 2, ' ', tabwriter.AlignRight)
		fmt.Fprintf(tw, "%s\tRUNS\tBYTES\tGB\tCOPIED\tDELETED\t\n", pgstate.MonthStart(m).Format("2006-01"))
		for _, u := range append(per, pgstate.UsageTotal{PairName: "TOTAL", Runs: total.Runs, Bytes: total.Bytes, Copied: total.Copied, Deleted: total.Deleted}) {
			fmt.Fprintf(tw, "%s\t%d\t%d\t%.3f\t%d\t%d\t\n", u.PairName, u.Runs, u.Bytes, float64(u.Bytes)/1e9, u.Copied, u.Deleted)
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
		dup, err := jobs.Enqueue(ctx, db, jobs.SyncPairArgs{PairID: p.ID, Full: *full})
		if err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 1
		}
		if dup {
			fmt.Fprintf(stdout, "pair %q already queued or running\n", pos[0])
		} else {
			fmt.Fprintf(stdout, "pair %q queued\n", pos[0])
		}
	case "user add":
		r, err := auth.ParseRole(*role)
		if err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 2
		}
		pw := os.Getenv("CLOUDSYNC_NEW_PASSWORD")
		if pw == "" {
			fmt.Fprint(stderr, "password (input is visible; or set CLOUDSYNC_NEW_PASSWORD): ")
			line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
			pw = strings.TrimRight(line, "\r\n")
		}
		hash, err := auth.HashPassword(pw)
		if err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 2
		}
		u, err := db.CreateUser(ctx, pos[0], hash, string(r))
		if err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 1
		}
		_ = db.Audit(ctx, "cli", "user.create", u.Email+" ("+u.Role+")", "")
		fmt.Fprintf(stdout, "user %s created as %s; they set up MFA at first login\n", u.Email, u.Role)
	case "user list":
		us, err := db.Users(ctx)
		if err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 1
		}
		tw := tabwriter.NewWriter(stdout, 0, 0, 2, ' ', 0)
		fmt.Fprintln(tw, "EMAIL\tROLE\tMFA\tSTATUS")
		for _, u := range us {
			mfa, st := "pending", "active"
			if u.MFAEnrolled {
				mfa = "on"
			}
			if u.Disabled {
				st = "disabled"
			}
			fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", u.Email, u.Role, mfa, st)
		}
		tw.Flush()
	case "user reset-mfa":
		u, err := db.UserByEmail(ctx, pos[0])
		if err == nil {
			err = db.ResetTOTP(ctx, u.ID)
		}
		if err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 1
		}
		_ = db.Audit(ctx, "cli", "user.reset_mfa", u.Email, "")
		fmt.Fprintf(stdout, "MFA reset for %s; they enroll again at next login\n", u.Email)
	case "user staff": // the site's own team; the panel appoints all but the owner
		rank := pos[1]
		if rank == "none" {
			rank = ""
		} else if !slices.Contains([]string{pgstate.StaffOwner, pgstate.StaffAdmin, pgstate.StaffOperator}, rank) {
			fmt.Fprintln(stderr, "error: owner, admin, operator or none")
			return 2
		}
		u, err := db.UserByEmail(ctx, pos[0])
		if err == nil {
			err = db.SetStaff(ctx, u.ID, rank)
		}
		if err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 1
		}
		_ = db.Audit(ctx, "cli", "site.team", u.Email+" role="+rank, "")
		fmt.Fprintf(stdout, "%s: %s in the team of this site\n", u.Email, pos[1])
	case "serve":
		token := os.Getenv("CLOUDSYNC_API_TOKEN")
		if token != "" && len(token) < 16 {
			fmt.Fprintln(stderr, "error: CLOUDSYNC_API_TOKEN must be at least 16 characters")
			return 2
		}
		box, err := auth.NewBox(os.Getenv("CLOUDSYNC_SECRET_KEY"))
		if err != nil {
			fmt.Fprintln(stderr, "error:", err, "(it encrypts users' MFA secrets; keep it stable)")
			return 2
		}
		if us, err := db.Users(ctx); err == nil && len(us) == 0 && token == "" {
			fmt.Fprintln(stderr, "no users yet: create the first admin with `cloudsync user add EMAIL --role admin`")
		}
		if err := jobs.Migrate(ctx, db); err != nil {
			fmt.Fprintln(stderr, "error: queue schema:", err)
			return 1
		}
		panel := web.Panel()
		conns, err := connManager(db)
		if err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 2
		}
		srv := &api.Server{DB: db, Token: token, Box: box, Validate: registry.Validate, Panel: panel, InsecureCookies: *insecure, Conns: conns,
			Open: jobs.Opener(openFn), DisableSignup: os.Getenv("CLOUDSYNC_DISABLE_SIGNUP") == "1",
			TrustProxy: os.Getenv("CLOUDSYNC_TRUST_PROXY") == "1"}
		mails, err := mailer.FromEnv(os.Getenv)
		if err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 2
		}
		if mails != nil {
			srv.PublicURL, srv.SendReset = strings.TrimRight(os.Getenv("CLOUDSYNC_PUBLIC_URL"), "/"), mails.Reset
			srv.SendConfirm = mails.Confirm
			srv.SendMoved = mails.Moved
			go dailyMails(ctx, db, mails, stderr)
		}
		if conns != nil {
			atOnce, err := freeTransfers()
			if err != nil {
				fmt.Fprintln(stderr, "error:", err)
				return 2
			}
			files, err := maxFiles()
			if err != nil {
				fmt.Fprintln(stderr, "error:", err)
				return 2
			}
			srv.Transfers = &transfer.Manager{Open: conns.OpenAt, Limits: conns.Limits, Slots: files, Meter: db.RecordTransfer, Left: transferLeft(db),
				MaxRunning: func(org int64) int {
					if org == pgstate.DefaultOrg {
						return 0
					}
					return atOnce
				},
				Finished: func(st transfer.Status) {
					_ = db.Notify(context.Background(), st.Request.Org, "transfers")
					if mails != nil && st.State != transfer.Held {
						go func() {
							// what the person chose to hear about; unknown people get all
							if u, err := db.UserByEmail(context.Background(), st.By); err == nil && (st.Request.Mail == nil || !*st.Request.Mail) && !wantsMail(u.MailTell, st.State) {
								return
							}
							if err := mails.TransferEnded(st); err != nil {
								fmt.Fprintln(stderr, "transfer mail:", err)
							}
						}()
					}
				},
				Store: transferStore{db}, Scope: pgstate.WithOrg,
				Logf: func(f string, a ...any) { fmt.Fprintf(stderr, f+"\n", a...) }}
		}
		if srv.Transfers != nil { // resumes interrupted transfers; saves the running ones at shutdown
			kctx, stop := context.WithCancel(ctx)
			kept := make(chan struct{})
			go func() { defer close(kept); srv.Transfers.Keeper(kctx) }()
			defer func() { stop(); <-kept }()
		}
		if conns != nil { // ends share links whose time is over
			sctx, stop := context.WithCancel(ctx)
			defer stop()
			go srv.KeepShares(sctx)
		}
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
		conns, err := connManager(db)
		if err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 2
		}
		files, err := maxFiles()
		if err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 2
		}
		jc := jobs.Config{Workers: *workers, Transfers: *transfers, Slots: files,
			Logf: func(f string, a ...any) { fmt.Fprintf(stderr, f+"\n", a...) }}
		if u := os.Getenv("CLOUDSYNC_WEBHOOK_URL"); u != "" {
			jc.Notify = jobs.NewNotifier(u)
		}
		if conns != nil {
			jc.OpenConn, jc.Key = conns.Open, conns.Key
		} else {
			fmt.Fprintln(stderr, "note: CLOUDSYNC_SECRET_KEY not set; pairs with stored connections will fail")
		}
		client, err := jobs.NewClient(db, jobs.Opener(openFn), jc)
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
		select { // the ended ctx stops the client; runs still going after a moment are interrupted
		case <-client.Stopped():
		case <-time.After(25 * time.Second):
			fmt.Fprintln(stderr, "error: stop: runs did not end in time")
			return 1
		}
	}
	return 0
}

// connManager builds the stored-connection manager from the environment, or
// nil when CLOUDSYNC_SECRET_KEY is unset. Delegated Microsoft sign-in needs
// CLOUDSYNC_MS_CLIENT_ID, CLOUDSYNC_MS_CLIENT_SECRET and CLOUDSYNC_PUBLIC_URL
// (CLOUDSYNC_MS_AUTHORITY for national clouds, e.g. https://login.microsoftonline.us).
// Google Drive sign-in needs CLOUDSYNC_GOOGLE_CLIENT_ID, CLOUDSYNC_GOOGLE_CLIENT_SECRET
// and CLOUDSYNC_PUBLIC_URL; Dropbox needs CLOUDSYNC_DROPBOX_APP_KEY and
// CLOUDSYNC_DROPBOX_APP_SECRET, Box CLOUDSYNC_BOX_CLIENT_ID and
// CLOUDSYNC_BOX_CLIENT_SECRET. All providers use the same callback.
func connManager(db *pgstate.DB) (*connections.Manager, error) {
	key := os.Getenv("CLOUDSYNC_SECRET_KEY")
	if key == "" {
		return nil, nil
	}
	box, err := auth.NewBoxFor(key, "connections")
	if err != nil {
		return nil, err
	}
	m := &connections.Manager{DB: db, Box: box, MS: connections.MicrosoftApp{
		ClientID: os.Getenv("CLOUDSYNC_MS_CLIENT_ID"), ClientSecret: os.Getenv("CLOUDSYNC_MS_CLIENT_SECRET"),
		Tenant: os.Getenv("CLOUDSYNC_MS_TENANT")}, Authority: os.Getenv("CLOUDSYNC_MS_AUTHORITY"),
		Google: connections.GoogleApp{ClientID: os.Getenv("CLOUDSYNC_GOOGLE_CLIENT_ID"),
			ClientSecret: os.Getenv("CLOUDSYNC_GOOGLE_CLIENT_SECRET")},
		Dropbox: connections.DropboxApp{ClientID: os.Getenv("CLOUDSYNC_DROPBOX_APP_KEY"),
			ClientSecret: os.Getenv("CLOUDSYNC_DROPBOX_APP_SECRET")},
		BoxCloud: connections.BoxApp{ClientID: os.Getenv("CLOUDSYNC_BOX_CLIENT_ID"),
			ClientSecret: os.Getenv("CLOUDSYNC_BOX_CLIENT_SECRET")},
		Yandex: connections.YandexApp{ClientID: os.Getenv("CLOUDSYNC_YANDEX_CLIENT_ID"),
			ClientSecret: os.Getenv("CLOUDSYNC_YANDEX_CLIENT_SECRET")},
		S3Endpoint: os.Getenv("CLOUDSYNC_S3_BROWSE_ENDPOINT"), GCSEndpoint: os.Getenv("CLOUDSYNC_GCS_BROWSE_ENDPOINT"),
		AllowPrivateHosts: os.Getenv("CLOUDSYNC_ALLOW_PRIVATE_HOSTS") == "1"}
	if pub := strings.TrimRight(os.Getenv("CLOUDSYNC_PUBLIC_URL"), "/"); pub != "" {
		m.MS.RedirectURL = pub + "/api/v1/connections/oauth/callback"
		m.Google.RedirectURL = m.MS.RedirectURL
		m.Dropbox.RedirectURL = m.MS.RedirectURL
		m.BoxCloud.RedirectURL = m.MS.RedirectURL
		m.Yandex.RedirectURL = m.MS.RedirectURL
	}
	return m, nil
}

// wantsMail reports whether a transfer that ended in state is mailed to a
// user who chose tell.
func wantsMail(tell, state string) bool {
	switch tell {
	case "never", "daily": // daily: one mail a day instead
		return false
	case "finished":
		return state == transfer.Done
	case "stopped":
		return state != transfer.Done
	}
	return true
}

// dailyMails looks every hour for users whose daily summary is due.
func dailyMails(ctx context.Context, db *pgstate.DB, mails *mailer.Mailer, stderr io.Writer) {
	for {
		list, err := db.DueSummaries(ctx)
		if err != nil && ctx.Err() == nil {
			fmt.Fprintln(stderr, "daily mail:", err)
		}
		for _, u := range list {
			var sts []transfer.Status
			for _, raw := range u.Transfers {
				var st transfer.Status
				if json.Unmarshal(raw, &st) == nil {
					sts = append(sts, st)
				}
			}
			if err := mails.Summary(u.Email, u.Lang, sts); err != nil {
				_ = db.UndoSummary(ctx, u.Email, u.Before)
				fmt.Fprintln(stderr, "daily mail:", err)
			}
		}
		select {
		case <-time.After(time.Hour):
		case <-ctx.Done():
			return
		}
	}
}
