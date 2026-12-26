package connections_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"

	"github.com/ugurunaldi-rgb/project-sync/auth"
	"github.com/ugurunaldi-rgb/project-sync/connections"
	"github.com/ugurunaldi-rgb/project-sync/internal/boxfake"
	"github.com/ugurunaldi-rgb/project-sync/internal/drivefake"
	"github.com/ugurunaldi-rgb/project-sync/internal/dropboxfake"
	"github.com/ugurunaldi-rgb/project-sync/internal/graphfake"
	"github.com/ugurunaldi-rgb/project-sync/internal/s3fake"
	"github.com/ugurunaldi-rgb/project-sync/provider"
	"github.com/ugurunaldi-rgb/project-sync/state/pgstate"
)

// idp is a fake Microsoft identity platform (token endpoint + Graph /me).
type idp struct {
	mu        sync.Mutex
	srv       *httptest.Server
	challenge string // from the authorize URL
	code      string
	refresh   string // currently valid refresh token
	rotations int
	ccCalls   int
}

func newIDP(t *testing.T) *idp {
	p := &idp{code: "the-code"}
	p.srv = httptest.NewServer(http.HandlerFunc(p.serve))
	t.Cleanup(p.srv.Close)
	return p
}

func (p *idp) serve(w http.ResponseWriter, r *http.Request) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if r.URL.Path == "/me" {
		if r.Header.Get("Authorization") != "Bearer "+graphfake.Token {
			w.WriteHeader(401)
			return
		}
		fmt.Fprint(w, `{"userPrincipalName":"ali@corp.example"}`)
		return
	}
	if !strings.HasSuffix(r.URL.Path, "/oauth2/v2.0/token") {
		w.WriteHeader(404)
		return
	}
	_ = r.ParseForm()
	f := r.PostForm
	bad := func(msg string) {
		w.WriteHeader(400)
		fmt.Fprintf(w, `{"error":"invalid_grant","error_description":%q}`, msg)
	}
	ok := func(refresh string) {
		w.Header().Set("Content-Type", "application/json")
		out := map[string]any{"access_token": graphfake.Token, "token_type": "Bearer", "expires_in": 3600}
		if refresh != "" {
			out["refresh_token"] = refresh
		}
		_ = json.NewEncoder(w).Encode(out)
	}
	switch f.Get("grant_type") {
	case "client_credentials":
		id, secret, hasBasic := r.BasicAuth()
		if !hasBasic {
			id, secret = f.Get("client_id"), f.Get("client_secret")
		}
		if id != "app-id" || secret != "app-secret" || !strings.HasPrefix(r.URL.Path, "/tenant-1/") {
			bad("bad client")
			return
		}
		p.ccCalls++
		ok("")
	case "authorization_code":
		sum := sha256.Sum256([]byte(f.Get("code_verifier")))
		if f.Get("code") != p.code || base64.RawURLEncoding.EncodeToString(sum[:]) != p.challenge ||
			f.Get("client_secret") != "ms-secret" || f.Get("redirect_uri") != "https://panel.example/cb" {
			bad("bad code exchange")
			return
		}
		p.code = "" // single use
		p.refresh = "rt-0"
		ok(p.refresh)
	case "refresh_token":
		if f.Get("refresh_token") != p.refresh || p.refresh == "" {
			bad("bad refresh token")
			return
		}
		p.rotations++
		p.refresh = fmt.Sprintf("rt-%d", p.rotations)
		ok(p.refresh)
	default:
		bad("grant")
	}
}

func setup(t *testing.T) (*connections.Manager, *idp) {
	dsn := os.Getenv("PGSTATE_TEST_URL")
	if dsn == "" {
		t.Skip("PGSTATE_TEST_URL not set")
	}
	db, err := pgstate.Open(context.Background(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	box, _ := auth.NewBoxFor(strings.Repeat("k", 32), "connections")
	p := newIDP(t)
	return &connections.Manager{DB: db, Box: box, Authority: p.srv.URL, GraphURL: p.srv.URL,
		MS: connections.MicrosoftApp{ClientID: "ms-app", ClientSecret: "ms-secret", RedirectURL: "https://panel.example/cb"}}, p
}

func name(t *testing.T) string { return fmt.Sprintf("%s-%d", t.Name(), time.Now().UnixNano()) }

func graphEndpoint(t *testing.T) string {
	return strings.TrimSuffix(graphfake.New(t).URL, "/me/drive")
}

func roundTrip(t *testing.T, p provider.Provider) {
	t.Helper()
	ctx := context.Background()
	if _, err := p.Put(ctx, "a/b.txt", bytes.NewReader([]byte("hi")), provider.PutMeta{Size: 2}); err != nil {
		t.Fatal(err)
	}
	rc, _, err := p.Get(ctx, "a/b.txt", nil)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(rc)
	rc.Close()
	if string(b) != "hi" {
		t.Fatalf("got %q", b)
	}
}

func TestOneDriveAppConnection(t *testing.T) {
	m, idp := setup(t)
	ctx := context.Background()
	n := name(t)
	c, err := m.Create(ctx, connections.Input{Name: n, Kind: connections.OneDriveApp,
		Meta: map[string]string{"tenant_id": "tenant-1", "client_id": "app-id"}, Secret: connections.Secret{ClientSecret: "app-secret"}}, "admin@x")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = m.DB.DeleteConnection(ctx, c.ID) })
	if strings.Contains(c.Sealed, "app-secret") || c.Meta["client_id"] != "app-id" {
		t.Fatalf("stored connection leaks or lost data: %+v", c)
	}
	p, err := m.Open(ctx, c.ID, "onedrive://me/backup", graphEndpoint(t))
	if err != nil {
		t.Fatal(err)
	}
	roundTrip(t, p)
	if idp.ccCalls != 1 {
		t.Fatalf("token requested %d times, want 1 (cached)", idp.ccCalls)
	}
	if _, err := m.Open(ctx, c.ID, "s3://bucket/x", ""); err == nil {
		t.Fatal("onedrive connection opened an s3 URI")
	}
}

func TestOneDriveOAuthConnection(t *testing.T) {
	m, idp := setup(t)
	ctx := context.Background()
	n := name(t)
	authURL, err := m.StartOAuth(ctx, n, "admin@x")
	if err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(authURL)
	q := u.Query()
	if u.Path != "/organizations/oauth2/v2.0/authorize" || q.Get("client_id") != "ms-app" || q.Get("code_challenge_method") != "S256" ||
		q.Get("redirect_uri") != "https://panel.example/cb" || !strings.Contains(q.Get("scope"), "offline_access") {
		t.Fatalf("authorize URL: %s", authURL)
	}
	idp.challenge = q.Get("code_challenge")
	if _, _, err := m.FinishOAuth(ctx, "forged-state", idp.code); err == nil {
		t.Fatal("forged state accepted")
	}
	c, actor, err := m.FinishOAuth(ctx, q.Get("state"), idp.code)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = m.DB.DeleteConnection(ctx, c.ID) })
	if actor != "admin@x" || c.Kind != connections.OneDriveOAuth || c.Meta["account"] != "ali@corp.example" || strings.Contains(c.Sealed, "rt-0") {
		t.Fatalf("connection: %+v actor %q", c, actor)
	}
	if _, _, err := m.FinishOAuth(ctx, q.Get("state"), "the-code"); err == nil {
		t.Fatal("state reused")
	}

	p, err := m.Open(ctx, c.ID, "onedrive://me/", graphEndpoint(t))
	if err != nil {
		t.Fatal(err)
	}
	roundTrip(t, p)
	// The refresh rotated rt-0 to rt-1; the stored secret must follow, or the
	// next run would present a stale token.
	if idp.refresh != "rt-1" {
		t.Fatalf("refresh = %q", idp.refresh)
	}
	p2, _ := m.Open(ctx, c.ID, "onedrive://me/", graphEndpoint(t))
	if _, err := p2.Put(ctx, "x", bytes.NewReader(nil), provider.PutMeta{}); err != nil {
		t.Fatalf("second open with rotated token: %v", err)
	}
	if idp.refresh != "rt-2" {
		t.Fatalf("refresh after second open = %q", idp.refresh)
	}
}

func TestS3KeysConnection(t *testing.T) {
	m, _ := setup(t)
	m.AllowPrivateHosts = true // the fake S3 is on loopback
	ctx := context.Background()
	endpoint := aws.ToString(s3fake.Client(t, "bkt").Options().BaseEndpoint)
	c, err := m.Create(ctx, connections.Input{Name: name(t), Kind: connections.S3Keys, Meta: map[string]string{"region": "us-east-1"},
		Secret: connections.Secret{AccessKeyID: "AKIAEXAMPLEKEY1234", SecretAccessKey: "s3-secret"}}, "admin@x")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = m.DB.DeleteConnection(ctx, c.ID) })
	if c.Meta["account"] != "AKIA…1234" {
		t.Fatalf("meta = %v", c.Meta)
	}
	p, err := m.Open(ctx, c.ID, "s3://bkt/pre", endpoint)
	if err != nil {
		t.Fatal(err)
	}
	roundTrip(t, p)
}

func TestSealedSecretBoundToKeyAndName(t *testing.T) {
	m, _ := setup(t)
	ctx := context.Background()
	in := connections.Input{Name: name(t), Kind: connections.AzureConnStr,
		Secret: connections.Secret{ConnectionString: "DefaultEndpointsProtocol=https;AccountName=a;AccountKey=k"}}
	c, err := m.Create(ctx, in, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = m.DB.DeleteConnection(ctx, c.ID) })
	other, _ := auth.NewBoxFor(strings.Repeat("z", 32), "connections")
	wrong := &connections.Manager{DB: m.DB, Box: other}
	if _, err := wrong.Open(ctx, c.ID, "az://cont/x", ""); err == nil || strings.Contains(err.Error(), "AccountKey") {
		t.Fatalf("opened with the wrong key: %v", err)
	}
	// Ciphertext copied onto another connection does not open there.
	in.Name = name(t) + "-copy"
	c2, err := m.Create(ctx, in, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = m.DB.DeleteConnection(ctx, c2.ID) })
	if err := m.DB.UpdateConnectionSecret(ctx, c2.ID, c.Sealed); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Open(ctx, c2.ID, "az://cont/x", ""); err == nil {
		t.Fatal("ciphertext moved between connections still opens")
	}
	if _, err := m.Create(ctx, in, ""); err != pgstate.ErrConnExists {
		t.Fatalf("duplicate name: %v", err)
	}
}

func TestValidate(t *testing.T) {
	for _, in := range []connections.Input{
		{Kind: connections.OneDriveApp, Meta: map[string]string{"tenant_id": "t"}, Secret: connections.Secret{ClientSecret: "s"}},
		{Kind: connections.OneDriveApp, Meta: map[string]string{"tenant_id": "t", "client_id": "c"}},
		{Kind: connections.S3Keys, Secret: connections.Secret{AccessKeyID: "a"}},
		{Kind: connections.AzureConnStr},
		{Kind: connections.OneDriveOAuth},
		{Kind: connections.GDriveOAuth},
		{Kind: "ftp"},
		{Kind: connections.S3Keys, Meta: map[string]string{"password": "x"}, Secret: connections.Secret{AccessKeyID: "a", SecretAccessKey: "b"}},
	} {
		if connections.Validate(in) == nil {
			t.Errorf("accepted %+v", in)
		}
	}
}

// googleIDP is a fake Google OAuth server (token endpoint + Drive about).
type googleIDP struct {
	mu                  sync.Mutex
	srv                 *httptest.Server
	challenge, code     string
	refreshes, accesses int
}

func newGoogleIDP(t *testing.T) *googleIDP {
	g := &googleIDP{code: "g-code"}
	g.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		g.mu.Lock()
		defer g.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/drive/v3/about":
			if r.Header.Get("Authorization") != "Bearer g-access" || r.URL.Query().Get("fields") != "user(emailAddress)" {
				w.WriteHeader(401)
				return
			}
			fmt.Fprint(w, `{"user":{"emailAddress":"ayse@gmail.example"}}`)
		case "/token":
			_ = r.ParseForm()
			f := r.PostForm
			if f.Get("client_id") != "g-app" || f.Get("client_secret") != "g-secret" {
				w.WriteHeader(401)
				return
			}
			switch f.Get("grant_type") {
			case "authorization_code":
				sum := sha256.Sum256([]byte(f.Get("code_verifier")))
				if f.Get("code") != g.code || base64.RawURLEncoding.EncodeToString(sum[:]) != g.challenge ||
					f.Get("redirect_uri") != "https://panel.example/cb" {
					w.WriteHeader(400)
					fmt.Fprint(w, `{"error":"invalid_grant"}`)
					return
				}
				g.code = ""
				fmt.Fprint(w, `{"access_token":"g-access","token_type":"Bearer","expires_in":3600,"refresh_token":"g-rt"}`)
			case "refresh_token":
				if f.Get("refresh_token") != "g-rt" {
					w.WriteHeader(400)
					fmt.Fprint(w, `{"error":"invalid_grant"}`)
					return
				}
				g.refreshes++ // Google does not rotate: no refresh_token in the reply
				fmt.Fprint(w, `{"access_token":"g-access","token_type":"Bearer","expires_in":3600}`)
			default:
				w.WriteHeader(400)
			}
		default:
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(g.srv.Close)
	return g
}

func TestGDriveOAuthConnection(t *testing.T) {
	m, _ := setup(t)
	g := newGoogleIDP(t)
	m.Google = connections.GoogleApp{ClientID: "g-app", ClientSecret: "g-secret", RedirectURL: "https://panel.example/cb"}
	m.GoogleAuthURL, m.GoogleTokenURL, m.DriveURL = g.srv.URL+"/auth", g.srv.URL+"/token", g.srv.URL+"/drive/v3"
	ctx := context.Background()
	n := name(t)
	authURL, err := m.StartSignIn(ctx, connections.GDriveOAuth, n, "admin@x")
	if err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(authURL)
	q := u.Query()
	if u.Path != "/auth" || q.Get("client_id") != "g-app" || q.Get("code_challenge_method") != "S256" ||
		q.Get("access_type") != "offline" || !strings.Contains(q.Get("prompt"), "consent") ||
		q.Get("scope") != "https://www.googleapis.com/auth/drive" || q.Get("redirect_uri") != "https://panel.example/cb" {
		t.Fatalf("authorize URL: %s", authURL)
	}
	g.challenge = q.Get("code_challenge")
	c, actor, err := m.FinishOAuth(ctx, q.Get("state"), "g-code")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = m.DB.DeleteConnection(ctx, c.ID) })
	if actor != "admin@x" || c.Kind != connections.GDriveOAuth || c.Meta["account"] != "ayse@gmail.example" || strings.Contains(c.Sealed, "g-rt") {
		t.Fatalf("connection: %+v actor %q", c, actor)
	}
	if connections.Scheme(c.Kind) != "gdrive" {
		t.Fatalf("scheme %q", connections.Scheme(c.Kind))
	}

	fake, _ := drivefake.New(t)
	for i := 1; i <= 2; i++ { // the stored refresh token keeps working (Google does not rotate it)
		p, err := m.Open(ctx, c.ID, "gdrive://root/yedek/", fake.Endpoint())
		if err != nil {
			t.Fatal(err)
		}
		roundTrip(t, p)
		if g.refreshes != i {
			t.Fatalf("open %d: %d token refreshes", i, g.refreshes)
		}
	}
	if _, err := m.Open(ctx, c.ID, "onedrive://me/", ""); err == nil {
		t.Fatal("google connection opened a onedrive URI")
	}
	m.Google = connections.GoogleApp{}
	if _, err := m.Open(ctx, c.ID, "gdrive://root/", fake.Endpoint()); err == nil {
		t.Fatal("opened without a Google client configured")
	}
	if _, err := m.StartSignIn(ctx, connections.GDriveOAuth, n+"x", "admin@x"); err == nil {
		t.Fatal("sign-in started without a Google client configured")
	}
}

// A revoked sign-in shows as "reauth"; signing in again replaces the
// credentials in place (same id, so pairs keep working) and clears it.
func TestHealthAndReconnect(t *testing.T) {
	m, idp := setup(t)
	ctx := context.Background()
	n := name(t)
	signIn := func(start func() (string, error)) pgstate.Connection {
		t.Helper()
		authURL, err := start()
		if err != nil {
			t.Fatal(err)
		}
		q, _ := url.Parse(authURL)
		idp.mu.Lock()
		idp.challenge, idp.code = q.Query().Get("code_challenge"), "the-code"
		idp.mu.Unlock()
		c, _, err := m.FinishOAuth(ctx, q.Query().Get("state"), "the-code")
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	c := signIn(func() (string, error) { return m.StartOAuth(ctx, n, "admin@x") })
	t.Cleanup(func() { _ = m.DB.DeleteConnection(ctx, c.ID) })
	if c.Health != "" {
		t.Fatalf("new connection health = %q", c.Health)
	}
	if _, err := m.StartOAuth(ctx, n, "admin@x"); err == nil {
		t.Fatal("new sign-in reused an existing name")
	}

	c, err := m.Check(ctx, n)
	if err != nil || c.Health != connections.HealthOK || c.HealthAt == nil {
		t.Fatalf("check: %+v %v", c, err)
	}

	idp.mu.Lock()
	idp.refresh = "" // revoked at Microsoft
	idp.mu.Unlock()
	if c, err = m.Check(ctx, n); err != nil || c.Health != connections.HealthReauth || !strings.Contains(c.HealthError, "invalid_grant") {
		t.Fatalf("revoked: %+v %v", c, err)
	}

	// A failing run records it too.
	p, _ := m.Open(ctx, c.ID, "onedrive://me/", graphEndpoint(t))
	if _, err := p.Put(ctx, "x", bytes.NewReader(nil), provider.PutMeta{}); err == nil {
		t.Fatal("put with revoked sign-in succeeded")
	}

	again := signIn(func() (string, error) { return m.StartReconnect(ctx, n, "admin@x") })
	if again.ID != c.ID || again.Health != connections.HealthOK || again.HealthError != "" || again.Meta["account"] != "ali@corp.example" ||
		again.Meta["reconnect"] != "" {
		t.Fatalf("reconnected: %+v", again)
	}
	p, _ = m.Open(ctx, c.ID, "onedrive://me/", graphEndpoint(t))
	roundTrip(t, p)

	if _, err := m.StartReconnect(ctx, n+"-missing", "admin@x"); err == nil {
		t.Fatal("reconnect of a missing connection started")
	}
}

func TestClassify(t *testing.T) {
	if connections.Classify(nil) != connections.HealthOK || connections.Classify(fmt.Errorf("dial tcp: timeout")) != connections.HealthError {
		t.Fatal("classify")
	}
}

func TestEncryptionKeyValidate(t *testing.T) {
	good := base64.StdEncoding.EncodeToString(make([]byte, 32))
	if err := connections.Validate(connections.Input{Name: "k", Kind: connections.EncKey, Secret: connections.Secret{EncryptionKey: good}}); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"", "short", base64.StdEncoding.EncodeToString(make([]byte, 16))} {
		if connections.Validate(connections.Input{Name: "k", Kind: connections.EncKey, Secret: connections.Secret{EncryptionKey: bad}}) == nil {
			t.Fatalf("accepted %q", bad)
		}
	}
	if connections.KeyFingerprint(make([]byte, 32)) == "" {
		t.Fatal("fingerprint")
	}
}

func TestBrowseS3(t *testing.T) {
	m, _ := setup(t)
	ctx := context.Background()
	m.S3Endpoint = aws.ToString(s3fake.Client(t, "bkt").Options().BaseEndpoint)
	c, err := m.Create(ctx, connections.Input{Name: name(t), Kind: connections.S3Keys, Meta: map[string]string{"region": "us-east-1"},
		Secret: connections.Secret{AccessKeyID: "AKIAEXAMPLEKEY1234", SecretAccessKey: "s3-secret"}}, "admin@x")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = m.DB.DeleteConnection(ctx, c.ID) })
	p, rel, err := m.OpenAt(ctx, c.Name, "bkt/Docs")
	if err != nil || rel != "Docs" {
		t.Fatalf("open at: %q %v", rel, err)
	}
	for _, k := range []string{"Docs/a.txt", "Docs/Sub/b.txt", "top.txt"} {
		if _, err := p.Put(ctx, k, strings.NewReader("x"), provider.PutMeta{Size: 1}); err != nil {
			t.Fatal(err)
		}
	}
	list := func(path string) string {
		es, err := m.Browse(ctx, c.Name, path)
		if err != nil {
			t.Fatalf("browse %q: %v", path, err)
		}
		var out []string
		for _, e := range es {
			s := e.Path
			if e.Dir {
				s += "/"
			}
			out = append(out, s)
		}
		return strings.Join(out, ",")
	}
	if got := list(""); !strings.Contains(got, "bkt/") {
		t.Fatalf("root = %s", got)
	}
	if got := list("bkt"); got != "bkt/Docs/,bkt/top.txt" {
		t.Fatalf("bucket = %s", got)
	}
	if got := list("bkt/Docs"); got != "bkt/Docs/Sub/,bkt/Docs/a.txt" {
		t.Fatalf("Docs = %s", got)
	}
	if _, err := m.Browse(ctx, c.Name, "bkt/../x"); err == nil {
		t.Fatal("dot-dot accepted")
	}
	if _, _, err := m.OpenAt(ctx, c.Name, ""); !errors.Is(err, connections.ErrNeedFolder) {
		t.Fatalf("root open: %v", err)
	}
}

func TestS3RoleValidate(t *testing.T) {
	ok := connections.Input{Name: "r", Kind: connections.S3Role,
		Meta: map[string]string{"role_arn": "arn:aws:iam::123456789012:role/project-sync", "external_id": "ps-1234567890"}}
	if err := connections.Validate(ok); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []map[string]string{
		{"role_arn": "nope", "external_id": "ps-1234567890"},
		{"role_arn": "arn:aws:iam::1:role/x", "external_id": ""},
	} {
		if connections.Validate(connections.Input{Name: "r", Kind: connections.S3Role, Meta: bad}) == nil {
			t.Fatalf("accepted %v", bad)
		}
	}
	half := ok
	half.Secret = connections.Secret{AccessKeyID: "AKIA"}
	if connections.Validate(half) == nil {
		t.Fatal("half a base key accepted")
	}
	if connections.Scheme(connections.S3Role) != "s3" {
		t.Fatal("scheme")
	}
}

func TestDropboxOAuthConnection(t *testing.T) {
	m, _ := setup(t)
	var challenge string
	idp := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		f := r.PostForm
		w.Header().Set("Content-Type", "application/json")
		switch {
		case f.Get("client_id") != "db-key" || f.Get("client_secret") != "db-secret":
			w.WriteHeader(401)
		case f.Get("grant_type") == "authorization_code":
			sum := sha256.Sum256([]byte(f.Get("code_verifier")))
			if f.Get("code") != "db-code" || base64.RawURLEncoding.EncodeToString(sum[:]) != challenge {
				w.WriteHeader(400)
				fmt.Fprint(w, `{"error":"invalid_grant"}`)
				return
			}
			fmt.Fprint(w, `{"access_token":"db-access","token_type":"bearer","expires_in":14400,"refresh_token":"db-rt"}`)
		case f.Get("grant_type") == "refresh_token" && f.Get("refresh_token") == "db-rt":
			fmt.Fprint(w, `{"access_token":"db-access","token_type":"bearer","expires_in":14400}`)
		default:
			w.WriteHeader(400)
		}
	}))
	t.Cleanup(idp.Close)
	fake := dropboxfake.New(t)
	m.Dropbox = connections.DropboxApp{ClientID: "db-key", ClientSecret: "db-secret", RedirectURL: "https://panel.example/cb"}
	m.DropboxAuthURL, m.DropboxTokenURL, m.DropboxAPI = idp.URL+"/authorize", idp.URL+"/token", fake.URL+"/2"
	ctx := context.Background()
	n := name(t)
	authURL, err := m.StartSignIn(ctx, connections.DropboxOAuth, n, "admin@x")
	if err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(authURL)
	q := u.Query()
	if q.Get("client_id") != "db-key" || q.Get("token_access_type") != "offline" || q.Get("code_challenge_method") != "S256" {
		t.Fatalf("authorize URL: %s", authURL)
	}
	challenge = q.Get("code_challenge")
	c, _, err := m.FinishOAuth(ctx, q.Get("state"), "db-code")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = m.DB.DeleteConnection(ctx, c.ID) })
	if c.Kind != connections.DropboxOAuth || c.Meta["account"] != "fake@dropbox.test" || connections.Scheme(c.Kind) != "dropbox" {
		t.Fatalf("connection: %+v", c)
	}
	p, err := m.Open(ctx, c.ID, "dropbox://root/yedek/", "")
	if err != nil {
		t.Fatal(err)
	}
	roundTrip(t, p)
	if uri, _ := connections.URIFor(c.Kind, "a/b"); uri != "dropbox://root/a/b" {
		t.Fatalf("URIFor = %q", uri)
	}
	if f, ok := connections.FolderOf(c.Kind, "dropbox://root/a/b"); !ok || f != "a/b" {
		t.Fatalf("FolderOf = %q %v", f, ok)
	}
}

func TestBoxOAuthConnection(t *testing.T) {
	m, _ := setup(t)
	var refreshes int
	idp := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		f := r.PostForm
		w.Header().Set("Content-Type", "application/json")
		switch {
		case f.Get("client_id") != "box-id" || f.Get("client_secret") != "box-secret" || f.Has("code_verifier"):
			w.WriteHeader(401)
		case f.Get("grant_type") == "authorization_code" && f.Get("code") == "box-code":
			fmt.Fprint(w, `{"access_token":"box-access","token_type":"bearer","expires_in":1,"refresh_token":"box-rt-0"}`)
		case f.Get("grant_type") == "refresh_token" && f.Get("refresh_token") == fmt.Sprintf("box-rt-%d", refreshes):
			refreshes++ // Box rotates the refresh token on every use
			fmt.Fprintf(w, `{"access_token":"box-access","token_type":"bearer","expires_in":3600,"refresh_token":"box-rt-%d"}`, refreshes)
		default:
			w.WriteHeader(400)
			fmt.Fprint(w, `{"error":"invalid_grant"}`)
		}
	}))
	t.Cleanup(idp.Close)
	fake := boxfake.New(t)
	m.BoxCloud = connections.BoxApp{ClientID: "box-id", ClientSecret: "box-secret", RedirectURL: "https://panel.example/cb"}
	m.BoxAuthURL, m.BoxTokenURL, m.BoxAPI = idp.URL+"/authorize", idp.URL+"/token", fake.URL
	ctx := context.Background()
	n := name(t)
	authURL, err := m.StartSignIn(ctx, connections.BoxOAuth, n, "admin@x")
	if err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(authURL)
	q := u.Query()
	if u.Path != "/authorize" || q.Get("client_id") != "box-id" || q.Get("response_type") != "code" {
		t.Fatalf("authorize URL: %s", authURL)
	}
	c, _, err := m.FinishOAuth(ctx, q.Get("state"), "box-code")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = m.DB.DeleteConnection(ctx, c.ID) })
	if c.Kind != connections.BoxOAuth || c.Meta["account"] != "fake@box.test" || connections.Scheme(c.Kind) != "box" {
		t.Fatalf("connection: %+v", c)
	}
	for i := 1; i <= 2; i++ { // the second open uses the access token the first one stored
		p, err := m.Open(ctx, c.ID, "box://root/yedek/", "")
		if err != nil {
			t.Fatal(err)
		}
		roundTrip(t, p)
		if refreshes != 2 { // the account lookup at sign-in (expires_in 1), then once for both opens
			t.Fatalf("open %d: %d refreshes", i, refreshes)
		}
	}
}

// Box takes a refresh token once: many requests at the same moment, also from
// the server and the worker, must end in one refresh, not in "token expired".
func TestBoxRefreshOnce(t *testing.T) {
	m, _ := setup(t)
	var mu sync.Mutex
	var refreshes int
	idp := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		mu.Lock()
		defer mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		switch f := r.PostForm; {
		case f.Get("grant_type") == "authorization_code":
			fmt.Fprint(w, `{"access_token":"box-access","token_type":"bearer","expires_in":3600,"refresh_token":"box-rt-0"}`)
		case f.Get("refresh_token") == fmt.Sprintf("box-rt-%d", refreshes):
			refreshes++
			fmt.Fprintf(w, `{"access_token":"box-access","token_type":"bearer","expires_in":3600,"refresh_token":"box-rt-%d"}`, refreshes)
		default:
			w.WriteHeader(400)
			fmt.Fprint(w, `{"error":"invalid_grant","error_description":"Refresh token has expired"}`)
		}
	}))
	t.Cleanup(idp.Close)
	fake := boxfake.New(t)
	m.BoxCloud = connections.BoxApp{ClientID: "box-id", ClientSecret: "box-secret", RedirectURL: "https://panel.example/cb"}
	m.BoxAuthURL, m.BoxTokenURL, m.BoxAPI = idp.URL+"/authorize", idp.URL+"/token", fake.URL
	ctx := context.Background()
	authURL, err := m.StartSignIn(ctx, connections.BoxOAuth, name(t), "admin@x")
	if err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(authURL)
	c, _, err := m.FinishOAuth(ctx, u.Query().Get("state"), "box-code")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = m.DB.DeleteConnection(ctx, c.ID) })
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			p, err := m.Open(ctx, c.ID, "box://root/", "")
			if err == nil {
				_, err = p.List(ctx, "", "")
			}
			if err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if refreshes > 1 {
		t.Errorf("%d refreshes for eight requests at once", refreshes)
	}
}

// Removing a Box cloud ends the sign-in at Box too.
func TestBoxRevoke(t *testing.T) {
	m, _ := setup(t)
	var revoked string
	idp := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/revoke" {
			revoked = r.PostForm.Get("token")
			return
		}
		fmt.Fprint(w, `{"access_token":"box-access","token_type":"bearer","expires_in":3600,"refresh_token":"box-rt-9"}`)
	}))
	t.Cleanup(idp.Close)
	fake := boxfake.New(t)
	m.BoxCloud = connections.BoxApp{ClientID: "box-id", ClientSecret: "box-secret", RedirectURL: "https://panel.example/cb"}
	m.BoxAuthURL, m.BoxTokenURL, m.BoxAPI = idp.URL+"/authorize", idp.URL+"/token", fake.URL
	ctx := context.Background()
	authURL, err := m.StartSignIn(ctx, connections.BoxOAuth, name(t), "admin@x")
	if err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(authURL)
	c, _, err := m.FinishOAuth(ctx, u.Query().Get("state"), "box-code")
	if err != nil {
		t.Fatal(err)
	}
	if err := m.DB.DeleteConnection(ctx, c.ID); err != nil {
		t.Fatal(err)
	}
	if err := m.Revoke(ctx, c); err != nil || revoked != "box-rt-9" {
		t.Fatalf("revoked %q, %v", revoked, err)
	}
}
