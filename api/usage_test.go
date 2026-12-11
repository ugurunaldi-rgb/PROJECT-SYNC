package api_test

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/ugurunaldi-rgb/project-sync/state/pgstate"
)

func TestUsage(t *testing.T) {
	srv := setup(t)
	ctx := context.Background()
	name := fmt.Sprintf("usage-%d", time.Now().UnixNano())
	p, err := testDB.Pair(ctx, name, "onedrive://me/", "s3://b")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = testDB.DeletePair(ctx, p.ID) })
	if err := p.Meter(ctx, nil); err != nil {
		t.Fatal(err)
	}
	type total struct {
		PairName string `json:"pair_name"`
		Runs     int64  `json:"runs"`
		Bytes    int64  `json:"bytes"`
	}
	var out struct {
		Month string  `json:"month"`
		Total total   `json:"total"`
		Pairs []total `json:"pairs"`
	}
	get := func(q string) int {
		code, body := call(t, srv, "GET", "/api/v1/usage"+q, token, nil)
		out.Pairs = nil
		if code == 200 {
			if err := json.Unmarshal(body, &out); err != nil {
				t.Fatal(err)
			}
		}
		return code
	}
	if code := get("?month=2026-13"); code != 400 {
		t.Fatalf("bad month: %d", code)
	}
	if code := get("?month=2000-01"); code != 200 || out.Month != "2000-01" || out.Total.Runs != 0 || len(out.Pairs) != 0 {
		t.Fatalf("empty month: %d %+v", code, out)
	}
	recordBytes(t, p, 4096)
	if code := get(""); code != 200 || out.Month != time.Now().UTC().Format("2006-01") || out.Total.Bytes < 4096 {
		t.Fatalf("current month: %d %+v", code, out)
	}
	for _, r := range out.Pairs {
		if r.PairName == name && r.Bytes == 4096 && r.Runs == 1 {
			return
		}
	}
	t.Fatalf("pair %s missing: %+v", name, out.Pairs)
}

func recordBytes(t *testing.T, p *pgstate.Pair, n int64) {
	t.Helper()
	if err := p.RecordUsage(context.Background(), pgstate.Usage{Bytes: n, Copied: 1, Mode: "full"}); err != nil {
		t.Fatal(err)
	}
}
