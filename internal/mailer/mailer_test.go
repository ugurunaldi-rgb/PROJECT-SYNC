package mailer

import (
	"net/smtp"
	"strings"
	"testing"
	"time"

	"github.com/ugurunaldi-rgb/project-sync/transfer"
)

func TestTransferEnded(t *testing.T) {
	env := map[string]string{"CLOUDSYNC_SMTP_URL": "smtp://u:secret@mail.example:587", "CLOUDSYNC_MAIL_FROM": "bilgi@example.com"}
	m, err := FromEnv(func(k string) string { return env[k] })
	if err != nil || m == nil {
		t.Fatal(m, err)
	}
	var sent []string
	m.send = func(_ string, _ smtp.Auth, _ string, to []string, msg []byte) error {
		sent = append(sent, to[0]+"\n"+string(msg))
		return nil
	}
	start := time.Now().Add(-5 * time.Minute)
	end := time.Now()
	soon := start.Add(5 * time.Second)
	base := transfer.Status{By: "ayse@example.com", State: transfer.Done, Files: 3, FilesDone: 3, BytesDone: 2_500_000_000, Started: start, Finished: &end,
		Request: transfer.Request{Lang: "tr", Items: []transfer.Item{{Path: "chosen-by-someone"}}}}
	short, api, stopped := base, base, base
	short.Finished, api.By, stopped.State = &soon, "api-token", transfer.Canceled
	for _, st := range []transfer.Status{base, short, api, stopped} {
		if err := m.TransferEnded(st); err != nil {
			t.Fatal(err)
		}
	}
	if len(sent) != 1 || !strings.Contains(sent[0], "3 dosya (2,5 GB)") || !strings.Contains(sent[0], "Süre: 5 dk 0 sn · ortalama hız: 8,3 MB/sn") || strings.Contains(sent[0], "chosen-by-someone") {
		t.Fatalf("sent %q", sent)
	}
	if m, err := FromEnv(func(string) string { return "" }); m != nil || err != nil {
		t.Fatal("mail must be off when it is not set up")
	}
	env["CLOUDSYNC_SMTP_URL"] = "smtp://u:secret@"
	if _, err := FromEnv(func(k string) string { return env[k] }); err == nil || strings.Contains(err.Error(), "secret") {
		t.Fatalf("bad address: %v", err)
	}
}
