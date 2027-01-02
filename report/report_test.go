package report

import (
	"bytes"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/ugurunaldi-rgb/project-sync/record"
	"github.com/ugurunaldi-rgb/project-sync/transfer"
)

func entry(state string, files, done, skipped int64, errs ...string) record.Entry {
	start := time.Date(2027, 1, 1, 18, 24, 11, 0, time.UTC)
	end := start.Add(29*time.Minute + 50*time.Second)
	return record.Entry{Kind: record.Copy, Status: transfer.Status{ID: "0123456789abcdef", State: state,
		Request: transfer.Request{SrcConn: "Google Drive", DstConn: "Box", DstPath: "yedek", Items: []transfer.Item{{Path: "Fotoğraflar/Şişli", Dir: true}}},
		Files:   files, FilesDone: done, Skipped: skipped, Bytes: 5_000_000, BytesDone: 5_000_000, Errors: errs, Started: start, Finished: &end}}
}

func text(e record.Entry, lang string) string {
	var b strings.Builder
	for _, s := range content(e, lang, 180) {
		b.WriteString(s.title + "\n")
		for _, r := range s.rows {
			b.WriteString(r[0] + ": " + r[1] + "\n")
		}
	}
	return b.String()
}

func TestContent(t *testing.T) {
	got := text(entry(transfer.Done, 32, 30, 2), "tr")
	for _, want := range []string{"Google Drive", "Box / yedek", "Fotoğraflar/Şişli", "01.01.2027 21:24 (UTC+03:00)", "29 dk 50 sn", "30 kopyalandı, 2 zaten vardı", "Sayı tutuyor: 32 / 32", "Başarısız olan yok"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in\n%s", want, got)
		}
	}
	got = text(entry(transfer.Partial, 32, 30, 0, "a.txt: no space"), "en")
	for _, want := range []string{"Count does NOT match: 30 of 32", "a.txt: no space", "Partly done"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in\n%s", want, got)
		}
	}
	// only the first errors are kept on the record: say so
	many := make([]string, keptErrors)
	for i := range many {
		many[i] = "f: gone"
	}
	if got := text(entry(transfer.Partial, 100, 50, 0, many...), "en"); !strings.Contains(got, "Only the first 20 reasons are kept") {
		t.Error("a capped list of errors must say so:\n" + got)
	}
}

func TestPDF(t *testing.T) {
	for _, lang := range []string{"en", "tr", "es", "it", "de", "xx"} {
		var b bytes.Buffer
		if err := PDF(&b, entry(transfer.Partial, 2, 1, 0, strings.Repeat("uzun ", 400)), lang, 180); err != nil {
			t.Fatal(lang, err)
		}
		if !bytes.HasPrefix(b.Bytes(), []byte("%PDF")) {
			t.Fatal(lang, "not a PDF")
		}
	}
	// a sample to look at
	if out := os.Getenv("REPORT_SAMPLE"); out != "" {
		var b bytes.Buffer
		if err := PDF(&b, entry(transfer.Done, 32, 30, 2), "tr", 180); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(out, b.Bytes(), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}
