package flingsend

import (
	"bytes"
	"context"
	"crypto/rand"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

//go:embed page.html
var page []byte

//go:embed screens.js
var screens []byte

type config struct {
	Email string `json:"email"`
	Token []byte `json:"token"` // protected, see protect
}

type pending struct {
	Secret string `json:"secret"`
	Error  string `json:"error,omitempty"`
	Link   string `json:"link,omitempty"`
}

// App is one window: a page on this computer only, opened by the program.
type App struct {
	Base, Dir string
	Source    *Plan                // what was right-clicked; nil = opened by itself
	Open      func(address string) // shows an address in the browser
	Remove    func() error         // takes the program out of the right-click menu

	key  string
	seen atomic.Int64

	mu     sync.Mutex
	job    string // id of the send of this window
	busy   bool   // sending or taking back
	done   int    // files of the running work that are over
	total  int
	failed []string // of the last taking back
	broken string   // the record could not be written
	cancel context.CancelFunc
	link   string // held sign-in of the last refused one
}

// SetKey sets the secret of the window's page; Run makes its own.
func (a *App) SetKey(k string) { a.key = k }

func (a *App) read(name string, v any) {
	if b, err := os.ReadFile(filepath.Join(a.Dir, name)); err == nil {
		_ = json.Unmarshal(b, v)
	}
}

func (a *App) write(name string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(a.Dir, 0o700); err != nil {
		return err
	}
	tmp := filepath.Join(a.Dir, name+".new") // never leave half a file
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(a.Dir, name))
}

func (a *App) client() (*Client, string) {
	var cf config
	a.read("config.json", &cf)
	c := &Client{Base: a.Base}
	if t, err := unprotect(cf.Token); err == nil {
		c.Token = string(t)
	}
	return c, cf.Email
}

func (a *App) keepSession(me Me) error {
	t, err := protect([]byte(me.Token))
	if err != nil {
		return err
	}
	return a.write("config.json", config{me.Email, t})
}

// signedIn checks what a sign-in still needs before it can send.
func (a *App) signedIn(me Me) (needMFA bool, err error) {
	if !me.MFAOK && !me.Enrolled {
		return false, errors.New("set up two-step sign-in on the website first")
	}
	return !me.MFAOK, a.keepSession(me)
}

// Finish completes a Google or Microsoft sign-in from the flingsync:// address
// the browser opened. It runs in its own process; the window notices.
func (a *App) Finish(ctx context.Context, address string) error {
	u, err := url.Parse(address)
	if err != nil {
		return err
	}
	var p pending
	a.read("pending.json", &p)
	q := u.Query()
	if p.Secret == "" || q.Get("state") == "" {
		return errors.New("no sign-in was started here")
	}
	c := &Client{Base: a.Base}
	me, err := c.FinishOAuth(ctx, q.Get("state"), q.Get("code"), p.Secret)
	if err == nil {
		_, err = a.signedIn(me) // an account with two-step sign-in is asked for the code in the window
	}
	p = pending{}
	if err != nil {
		p.Error = err.Error()
		var said *APIError
		if errors.As(err, &said) {
			p.Link = said.Link
		}
	}
	return a.write("pending.json", p)
}

func newKey() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// begin claims the window for one piece of background work.
func (a *App) begin(total int) (context.Context, bool) {
	if a.busy {
		return nil, false
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.busy, a.cancel, a.done, a.total, a.failed = true, cancel, 0, total, []string{}
	return ctx, true
}

func (a *App) end() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.busy = false
	a.cancel()
}

// step notes that one more file is over, after writing down what became of it.
func (a *App) step(id string, l line) {
	err := a.append(id, l)
	a.mu.Lock()
	defer a.mu.Unlock()
	a.done++
	if err != nil {
		a.broken = err.Error()
		a.cancel() // without a record the next files could not be taken back
	}
}

func (a *App) start(c *Client, conn, folder string) (bool, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.Source == nil || a.job != "" || a.busy {
		return false, nil
	}
	id := newKey()
	if err := a.append(id, line{Head: &head{At: time.Now(), Conn: conn, Folder: folder, Name: a.Source.Name}}); err != nil {
		return false, err
	}
	ctx, _ := a.begin(len(a.Source.Files))
	a.job = id
	plan := *a.Source
	go func() {
		defer a.end()
		c.Send(ctx, conn, folder, plan, func(i Item) { a.step(id, line{Item: &i}) })
	}()
	return true, nil
}

// recall takes back, in the background, what is left of a send.
func (a *App) recall(c *Client, id string) bool {
	s, ok := a.load(id)
	a.mu.Lock()
	defer a.mu.Unlock()
	if !ok {
		return false
	}
	ctx, ok := a.begin(s.left())
	if !ok {
		return false
	}
	go func() {
		defer a.end()
		for i, it := range s.items {
			if it.Receipt == "" || s.recalled[i] {
				continue
			}
			err := c.Recall(ctx, it.Receipt)
			var said *APIError
			if err == nil || errors.As(err, &said) && said.Status == http.StatusNotFound && said.Message == "file not found" {
				a.step(id, line{Recalled: &i})
				continue
			}
			a.mu.Lock()
			a.done++
			a.failed = append(a.failed, it.Local+": "+err.Error())
			a.mu.Unlock()
			if ctx.Err() != nil {
				return
			}
		}
	}()
	return true
}

// Handler serves the window. Only its own page gets answers: it alone knows
// the key, and the Host check stops other sites from pointing a name here.
func (a *App) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; connect-src 'self'; img-src data:")
		_, _ = w.Write(bytes.Replace(page, []byte("/*screens*/"), screens, 1))
	})
	api := func(pattern string, h func(r *http.Request, in map[string]string, c *Client) (any, error)) {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			host, _, _ := net.SplitHostPort(r.Host)
			if a.key == "" || r.Header.Get("X-FS") != a.key || host != "127.0.0.1" {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			a.seen.Store(time.Now().UnixNano())
			in := map[string]string{}
			_ = json.NewDecoder(r.Body).Decode(&in)
			c, _ := a.client()
			out, err := h(r, in, c)
			w.Header().Set("Content-Type", "application/json")
			if err != nil {
				var said *APIError
				if errors.As(err, &said) && said.Status == http.StatusUnauthorized && !strings.HasPrefix(r.URL.Path, "/x/signin") && said.Message != "mfa required" {
					_ = a.write("config.json", config{})
				}
				w.WriteHeader(http.StatusBadGateway)
				out = map[string]string{"error": err.Error()}
			}
			_ = json.NewEncoder(w).Encode(out)
		})
	}
	mux.Handle("/x/api/", a.proxy())
	api("GET /x/state", func(r *http.Request, _ map[string]string, c *Client) (any, error) {
		var p pending
		a.read("pending.json", &p)
		_, email := a.client()
		a.mu.Lock()
		defer a.mu.Unlock()
		if p.Link != "" {
			a.link = p.Link
		}
		var source any
		if a.Source != nil {
			source = map[string]any{"name": a.Source.Name, "files": len(a.Source.Files), "bytes": a.Source.Bytes, "skipped": a.Source.Skipped}
		}
		var job any
		if s, ok := a.load(a.job); ok {
			job = s.view()
		}
		authError := p.Error
		if a.broken != "" {
			authError = a.broken
		}
		return map[string]any{"signedIn": c.Token != "", "email": email, "source": source, "job": job, "busy": a.busy,
			"done": a.done, "total": a.total, "failed": a.failed,
			"history": a.history(), "authError": authError, "canRemove": a.Remove != nil}, nil
	})
	api("POST /x/open", func(r *http.Request, in map[string]string, _ *Client) (any, error) {
		if u, err := url.Parse(in["url"]); err != nil || u.Scheme != "https" || u.Host == "" {
			return nil, errors.New("this address is not safe to open")
		}
		a.Open(in["url"])
		return map[string]bool{}, nil
	})
	api("POST /x/signin", func(r *http.Request, in map[string]string, c *Client) (any, error) {
		c.Token = ""
		a.mu.Lock()
		link := a.link
		a.mu.Unlock()
		me, err := c.SignIn(r.Context(), in["email"], in["password"], link)
		if err != nil {
			return nil, err
		}
		_ = a.write("pending.json", pending{})
		mfa, err := a.signedIn(me)
		return map[string]bool{"mfa": mfa}, err
	})
	api("POST /x/mfa", func(r *http.Request, in map[string]string, c *Client) (any, error) {
		return map[string]bool{}, c.VerifyMFA(r.Context(), in["code"])
	})
	api("POST /x/oauth", func(r *http.Request, in map[string]string, c *Client) (any, error) {
		c.Token = ""
		address, secret, err := c.StartOAuth(r.Context(), in["provider"])
		if err != nil {
			return nil, err
		}
		if err := a.write("pending.json", pending{Secret: secret}); err != nil {
			return nil, err
		}
		if u, err := url.Parse(address); err != nil || u.Scheme != "https" {
			return nil, errors.New("the server sent an address that is not safe to open")
		}
		a.Open(address)
		return map[string]bool{}, nil
	})
	api("GET /x/targets", func(r *http.Request, _ map[string]string, c *Client) (any, error) {
		t, err := c.Targets(r.Context())
		out := []map[string]any{}
		for _, x := range t {
			out = append(out, map[string]any{"name": x.Name, "root": x.Root, "needsFolder": NeedsFolder(x.Kind)})
		}
		return out, err
	})
	api("GET /x/folders", func(r *http.Request, _ map[string]string, c *Client) (any, error) {
		return c.Folders(r.Context(), r.URL.Query().Get("conn"), r.URL.Query().Get("path"))
	})
	api("POST /x/send", func(r *http.Request, in map[string]string, c *Client) (any, error) {
		ok, err := a.start(c, in["conn"], in["folder"])
		if err == nil && !ok {
			err = errors.New("this was already sent")
		}
		return map[string]bool{}, err
	})
	api("POST /x/stop", func(r *http.Request, _ map[string]string, c *Client) (any, error) {
		a.mu.Lock()
		defer a.mu.Unlock()
		if a.cancel != nil {
			a.cancel()
		}
		return map[string]bool{}, nil
	})
	api("POST /x/recall", func(r *http.Request, in map[string]string, c *Client) (any, error) {
		if !a.recall(c, in["id"]) {
			return nil, errors.New("wait until the other work has ended")
		}
		return map[string]bool{}, nil
	})
	api("POST /x/signout", func(r *http.Request, _ map[string]string, c *Client) (any, error) {
		_ = c.call(r.Context(), "POST", "/auth/logout", nil, nil)
		return map[string]bool{}, a.write("config.json", config{})
	})
	api("POST /x/remove", func(r *http.Request, _ map[string]string, _ *Client) (any, error) {
		if a.Remove == nil {
			return nil, errors.New("not available")
		}
		return map[string]bool{}, a.Remove()
	})
	return mux
}

// proxy passes the window's requests under /x/api/ to the server's API with
// the stored session. The same key and Host check as above guard it.
func (a *App) proxy() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, _ := net.SplitHostPort(r.Host)
		if a.key == "" || r.Header.Get("X-FS") != a.key || host != "127.0.0.1" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		a.seen.Store(time.Now().UnixNano())
		c, _ := a.client()
		base, err := url.Parse(strings.TrimRight(c.Base, "/"))
		if err != nil {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		(&httputil.ReverseProxy{Rewrite: func(p *httputil.ProxyRequest) {
			p.Out.URL.Path = "/api/v1/" + strings.TrimPrefix(p.In.URL.Path, "/x/api/")
			p.Out.URL.RawPath = ""
			p.SetURL(base)
			for _, h := range []string{"X-FS", "Cookie", "Origin", "Referer", "Authorization"} {
				p.Out.Header.Del(h)
			}
			p.Out.Header.Set("X-CloudSync-Client", "app")
			if c.Token != "" {
				p.Out.Header.Set("Authorization", "Bearer "+c.Token)
			}
		}}).ServeHTTP(w, r)
	})
}

// Run shows the window and returns when it has been closed for a while and
// nothing is being sent.
func (a *App) Run() error {
	a.key = newKey()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	srv := &http.Server{Handler: a.Handler(), ReadHeaderTimeout: 10 * time.Second}
	a.seen.Store(time.Now().UnixNano())
	go func() {
		for range time.Tick(5 * time.Second) {
			a.mu.Lock()
			busy := a.busy
			a.mu.Unlock()
			// Browsers slow down a hidden window, so wait well over a minute.
			if !busy && time.Since(time.Unix(0, a.seen.Load())) > 10*time.Minute {
				_ = srv.Close()
				return
			}
		}
	}()
	a.Open("http://" + l.Addr().String() + "/#" + a.key)
	if err := srv.Serve(l); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
