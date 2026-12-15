package api

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/ugurunaldi-rgb/project-sync/state/pgstate"
)

// GET /api/v1/events is a Server-Sent Events stream of change topics for the
// caller's tenant ("pairs", "connections", "transfers", "users", "org" or
// "*" = reload everything). The web panel and the mobile app keep one open
// and reload what changed, so work done in one shows up in the other at once.
// Events carry no data: clients refetch through the normal, role-checked API.

// hub fans announcements from Postgres out to the open streams.
type hub struct {
	once   sync.Once
	mu     sync.Mutex
	subs   map[int64]map[chan string]struct{}
	closed bool
	stop   context.CancelFunc
}

func (h *hub) subscribe(org int64) chan string {
	h.mu.Lock()
	defer h.mu.Unlock()
	ch := make(chan string, 16)
	if h.closed {
		close(ch)
		return ch
	}
	if h.subs == nil {
		h.subs = map[int64]map[chan string]struct{}{}
	}
	if h.subs[org] == nil {
		h.subs[org] = map[chan string]struct{}{}
	}
	h.subs[org][ch] = struct{}{}
	return ch
}

func (h *hub) unsubscribe(org int64, ch chan string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if _, ok := h.subs[org][ch]; ok {
		delete(h.subs[org], ch)
		close(ch)
	}
}

// dispatch delivers topic to org's streams (org 0: every stream). A stream
// that is too far behind misses the event rather than blocking the hub.
func (h *hub) dispatch(org int64, topic string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for o, set := range h.subs {
		if org != 0 && o != org {
			continue
		}
		for ch := range set {
			select {
			case ch <- topic:
			default:
			}
		}
	}
}

// close ends every stream (server shutdown).
func (h *hub) close() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.closed = true
	if h.stop != nil {
		h.stop()
	}
	for _, set := range h.subs {
		for ch := range set {
			close(ch)
		}
	}
	h.subs = nil
}

func (s *Server) startHub() {
	s.hub.once.Do(func() {
		ctx, cancel := context.WithCancel(context.Background())
		s.hub.mu.Lock()
		s.hub.stop = cancel
		s.hub.mu.Unlock()
		go func() { _ = s.DB.Listen(ctx, s.hub.dispatch) }()
	})
}

const ssePing = 25 * time.Second

func (s *Server) events(w http.ResponseWriter, r *http.Request) {
	org := pgstate.OrgOf(r.Context())
	ch := s.hub.subscribe(org)
	defer s.hub.unsubscribe(org, ch)
	s.startHub() // the first stream gets "*" once the hub listens

	rc := http.NewResponseController(w)
	_ = rc.SetWriteDeadline(time.Time{})
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-store")
	h.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	if _, err := w.Write([]byte("retry: 3000\n\n")); err != nil || rc.Flush() != nil {
		return
	}
	tick := time.NewTicker(ssePing)
	defer tick.Stop()
	for {
		var msg string
		select {
		case <-r.Context().Done():
			return
		case topic, ok := <-ch:
			if !ok {
				return
			}
			msg = "data: " + topic + "\n\n"
		case <-tick.C:
			msg = ": ping\n\n"
		}
		if _, err := w.Write([]byte(msg)); err != nil || rc.Flush() != nil {
			return
		}
	}
}

// statusWriter remembers the response status for announce.
type statusWriter struct {
	http.ResponseWriter
	code int
}

func (w *statusWriter) WriteHeader(code int) {
	if w.code == 0 {
		w.code = code
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusWriter) Write(b []byte) (int, error) {
	if w.code == 0 {
		w.code = http.StatusOK
	}
	return w.ResponseWriter.Write(b)
}

func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// changeTopic names what a successful write under /api/v1/ changed, or "".
func changeTopic(r *http.Request) string {
	if r.Method == http.MethodGet || r.Method == http.MethodHead {
		return ""
	}
	rest := strings.TrimPrefix(r.URL.Path, "/api/v1/")
	seg, _, _ := strings.Cut(rest, "/")
	switch seg {
	case "pairs", "connections", "transfers", "users", "org":
		if strings.HasSuffix(rest, "/preview") || rest == "connections/oauth/start" {
			return ""
		}
		return seg
	}
	return ""
}

// announce tells the tenant's other clients about a successful write.
func (s *Server) announce(ctx context.Context, topic string) {
	if topic == "" || s.DB == nil {
		return
	}
	_ = s.DB.Notify(context.WithoutCancel(ctx), pgstate.OrgOf(ctx), topic)
}
