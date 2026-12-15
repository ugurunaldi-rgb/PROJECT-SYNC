package jobs

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"mime"
	"net/http"
	"strings"
	"time"
)

// Event reports a change in a pair's run status. Only transitions are sent:
// a first failure (ok -> error), and the recovery after it (error -> ok).
// Retries of an already failing pair stay quiet.
type Event struct {
	Event    string    `json:"event"` // "run_failed" | "run_recovered" | "conflict" | "test"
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

// NewNotifier picks the format from the URL: "ntfy+https://ntfy.sh/TOPIC" sends
// a push notification through ntfy (phone/desktop app, no account needed);
// any other URL gets the JSON webhook.
func NewNotifier(url string) Notifier {
	if u, ok := strings.CutPrefix(url, "ntfy+"); ok {
		return Ntfy{URL: u}
	}
	return Webhook{URL: url}
}

func message(e Event) (title, body string) {
	if e.Event == "test" {
		return "PROJECT SYNC: test notification", "Notifications are working. If a pair fails, you will see it here."
	}
	if e.Event == "conflict" {
		return fmt.Sprintf("PROJECT SYNC: %s conflict", e.PairName), fmt.Sprintf("%s ↔ %s\n%s", e.Src, e.Dst, e.Error)
	}
	if e.Event == "run_failed" {
		return fmt.Sprintf("PROJECT SYNC: %s failed", e.PairName), fmt.Sprintf("%s → %s\n%s", e.Src, e.Dst, e.Error)
	}
	return fmt.Sprintf("PROJECT SYNC: %s is running again", e.PairName), fmt.Sprintf("%s → %s", e.Src, e.Dst)
}

// Ntfy publishes a plain-text message to an ntfy topic URL.
type Ntfy struct {
	URL    string
	Client *http.Client
}

func (n Ntfy) Notify(ctx context.Context, e Event) error {
	title, body := message(e)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, n.URL, strings.NewReader(truncate(body, 3500)))
	if err != nil {
		return err
	}
	req.Header.Set("Title", mime.QEncoding.Encode("utf-8", title))
	if e.Event == "run_failed" {
		req.Header.Set("Priority", "high")
		req.Header.Set("Tags", "x")
	} else if e.Event == "run_recovered" {
		req.Header.Set("Tags", "white_check_mark")
	} else {
		req.Header.Set("Tags", "bell")
	}
	return post(n.Client, req)
}

// Webhook POSTs each event as JSON. The body also carries "text" (Slack,
// Mattermost, Google Chat) and "content" (Discord) so chat webhooks show a
// readable line without any adapter in between.
type Webhook struct {
	URL    string
	Client *http.Client // default: 10 s timeout
}

func (w Webhook) Notify(ctx context.Context, e Event) error {
	title, detail := message(e)
	msg := title + "\n" + detail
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
	return post(w.Client, req)
}

func post(c *http.Client, req *http.Request) error {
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
