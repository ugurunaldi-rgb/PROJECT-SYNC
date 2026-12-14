package jobs

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

// Event reports a change in a pair's run status. Only transitions are sent:
// a first failure (ok -> error), and the recovery after it (error -> ok).
// Retries of an already failing pair stay quiet.
type Event struct {
	Event    string    `json:"event"` // "run_failed" | "run_recovered"
	PairID   int64     `json:"pair_id"`
	PairName string    `json:"pair_name"`
	Src      string    `json:"src"`
	Dst      string    `json:"dst"`
	Error    string    `json:"error,omitempty"`
	Time     time.Time `json:"time"`
}

// Notifier delivers events; errors are logged by the caller, never retried.
type Notifier interface {
	Notify(ctx context.Context, e Event) error
}

// transition returns the event for a status change, or "" when nothing changed.
func transition(prev, cur string) string {
	switch {
	case cur == "error" && prev != "error":
		return "run_failed"
	case cur == "ok" && prev == "error":
		return "run_recovered"
	}
	return ""
}

// Webhook POSTs each event as JSON. The body also carries "text" (Slack,
// Mattermost, Google Chat) and "content" (Discord) so chat webhooks show a
// readable line without any adapter in between.
type Webhook struct {
	URL    string
	Client *http.Client // default: 10 s timeout
}

func (w Webhook) Notify(ctx context.Context, e Event) error {
	msg := fmt.Sprintf("✅ PROJECT SYNC: %q yeniden çalışıyor (%s → %s)", e.PairName, e.Src, e.Dst)
	if e.Event == "run_failed" {
		msg = fmt.Sprintf("❌ PROJECT SYNC: %q başarısız (%s → %s): %s", e.PairName, e.Src, e.Dst, e.Error)
	}
	body, err := json.Marshal(struct {
		Event
		Text    string `json:"text"`
		Content string `json:"content"`
	}{e, msg, truncate(msg, 1900)})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, w.URL, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	c := w.Client
	if c == nil {
		c = &http.Client{Timeout: 10 * time.Second}
	}
	resp, err := c.Do(req)
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode >= 300 {
		return fmt.Errorf("webhook: HTTP %d", resp.StatusCode)
	}
	return nil
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}
