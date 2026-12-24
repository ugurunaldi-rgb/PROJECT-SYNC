// Package flingsend is the desktop app: it sends a file or folder of this
// computer to one of the signed-in user's clouds and can take it back.
package flingsend

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Client talks to the FlingSync server the way the phone app does: with the
// session token as a bearer token.
type Client struct {
	Base, Token string
	HTTP        *http.Client
}

// APIError is an answer of the server: unlike a broken connection, it says
// that nothing happened.
type APIError struct {
	Status  int
	Message string
	Link    string // a held sign-in that needs the password once
}

func (e *APIError) Error() string { return e.Message }

type Me struct {
	Email    string `json:"email"`
	MFAOK    bool   `json:"mfa_ok"`
	Enrolled bool   `json:"mfa_enrolled"`
	Token    string `json:"session_token"`
}

type Target struct {
	Name   string `json:"name"`
	Kind   string `json:"kind"`
	Root   string `json:"root"`
	Access string `json:"access"`
}

// writable lists the kinds that can receive files; true = their top level is a
// list of buckets, so a folder has to be chosen.
var writable = map[string]bool{"onedrive_oauth": false, "gdrive_oauth": false, "dropbox_oauth": false, "box_oauth": false,
	"ftp_login": false, "sftp_login": false, "webdav_login": false,
	"s3_keys": true, "s3_role": true, "azblob_connstr": true, "gcs_service_account": true}

// NeedsFolder reports a kind whose top level cannot receive files.
func NeedsFolder(kind string) bool { return writable[kind] }

func (c *Client) send(ctx context.Context, method, path string, body io.Reader, size int64, kind string, out any) error {
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(c.Base, "/")+"/api/v1"+path, body)
	if err != nil {
		return err
	}
	req.ContentLength = size // not inferred from a file
	req.Header.Set("Content-Type", kind)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("X-CloudSync-Client", "app")
	if c.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}
	h := c.HTTP
	if h == nil {
		h = http.DefaultClient
	}
	res, err := h.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		var e struct{ Error, Link string }
		_ = json.NewDecoder(io.LimitReader(res.Body, 1<<16)).Decode(&e)
		if e.Error == "" {
			e.Error = res.Status
		}
		return &APIError{res.StatusCode, e.Error, e.Link}
	}
	if out == nil {
		return nil
	}
	return json.NewDecoder(res.Body).Decode(out)
}

func (c *Client) call(ctx context.Context, method, path string, in, out any) error {
	var b []byte
	if in != nil {
		b, _ = json.Marshal(in)
	}
	return c.send(ctx, method, path, bytes.NewReader(b), int64(len(b)), "application/json", out)
}

func (c *Client) signedIn(me Me, err error) (Me, error) {
	if err == nil {
		c.Token = me.Token
	}
	return me, err
}

// SignIn signs in with a password; link is the held sign-in of an APIError.
func (c *Client) SignIn(ctx context.Context, email, password, link string) (me Me, err error) {
	err = c.call(ctx, "POST", "/auth/login", map[string]string{"email": email, "password": password, "link": link}, &me)
	return c.signedIn(me, err)
}

// VerifyMFA completes a sign-in with the code of the authenticator app.
func (c *Client) VerifyMFA(ctx context.Context, code string) error {
	return c.call(ctx, "POST", "/auth/mfa/verify", map[string]string{"code": code}, nil)
}

// StartOAuth returns the address to open in the browser and the secret that
// FinishOAuth needs.
func (c *Client) StartOAuth(ctx context.Context, provider string) (address, secret string, err error) {
	var out struct{ URL, Browser string }
	err = c.call(ctx, "POST", "/auth/oauth/start", map[string]string{"provider": provider, "account_type": "personal"}, &out)
	return out.URL, out.Browser, err
}

// FinishOAuth completes a Google or Microsoft sign-in.
func (c *Client) FinishOAuth(ctx context.Context, state, code, secret string) (me Me, err error) {
	err = c.call(ctx, "POST", "/auth/oauth/finish", map[string]string{"state": state, "code": code, "browser": secret}, &me)
	return c.signedIn(me, err)
}

// Targets lists the clouds files can be sent to.
func (c *Client) Targets(ctx context.Context) ([]Target, error) {
	var out struct{ Connections []Target }
	if err := c.call(ctx, "GET", "/connections", nil, &out); err != nil {
		return nil, err
	}
	return slices.DeleteFunc(out.Connections, func(t Target) bool {
		_, ok := writable[t.Kind]
		return !ok || t.Access == "read"
	}), nil
}

// Folders lists the folders in path of a cloud.
func (c *Client) Folders(ctx context.Context, conn, path string) ([]string, error) {
	var out struct {
		Entries []struct {
			Path string
			Dir  bool
		}
	}
	err := c.call(ctx, "GET", "/connections/"+url.PathEscape(conn)+"/browse?path="+url.QueryEscape(path), nil, &out)
	folders := []string{}
	for _, e := range out.Entries {
		if e.Dir {
			folders = append(folders, e.Path)
		}
	}
	return folders, err
}

// Recall takes one sent file back.
func (c *Client) Recall(ctx context.Context, receipt string) error {
	return c.call(ctx, "POST", "/uploads/recall", map[string]string{"receipt": receipt}, nil)
}

// File is one file to send; Rel is its name below the chosen folder.
type File struct {
	Abs, Rel string
	Size     int64
}

type Plan struct {
	Name    string
	Files   []File
	Bytes   int64
	Skipped []string // named to the user: nothing is left out silently
}

// PlanSend lists what sending path means. Links are not followed: they could
// lead anywhere on the computer.
func PlanSend(path string) (Plan, error) {
	path, err := filepath.Abs(path)
	if err != nil {
		return Plan{}, err
	}
	if _, err := os.Lstat(path); err != nil {
		return Plan{}, err
	}
	p := Plan{Name: filepath.Base(path), Files: []File{}, Skipped: []string{}}
	parent := filepath.Dir(path)
	filled := map[string]bool{}
	var folders []string
	err = filepath.WalkDir(path, func(at string, d fs.DirEntry, err error) error {
		rel, _ := filepath.Rel(parent, at)
		rel = filepath.ToSlash(rel)
		for dir := filepath.Dir(at); at != path && len(dir) >= len(path); dir = filepath.Dir(dir) {
			filled[dir] = true
		}
		if err != nil {
			p.Skipped = append(p.Skipped, rel)
			return nil
		}
		if d.IsDir() {
			folders = append(folders, at)
			return nil
		}
		info, err := d.Info()
		if err != nil || !info.Mode().IsRegular() {
			p.Skipped = append(p.Skipped, rel)
			return nil
		}
		p.Files = append(p.Files, File{at, rel, info.Size()})
		p.Bytes += info.Size()
		return nil
	})
	for _, f := range folders {
		if !filled[f] { // an empty folder has nothing to send
			rel, _ := filepath.Rel(parent, f)
			p.Skipped = append(p.Skipped, filepath.ToSlash(rel)+"/")
		}
	}
	return p, err
}

// Item is what became of one file.
type Item struct {
	Local   string `json:"local"`
	Remote  string `json:"remote,omitempty"`
	Receipt string `json:"receipt,omitempty"`
	Size    int64  `json:"size"`
	Error   string `json:"error,omitempty"`
	Unsure  bool   `json:"unsure,omitempty"` // the connection broke: it may have arrived
}

func (c *Client) upload(ctx context.Context, conn, folder string, f File) Item {
	it := Item{Local: f.Rel, Size: f.Size}
	file, err := os.Open(f.Abs)
	if err != nil {
		it.Error = err.Error()
		return it
	}
	defer file.Close()
	var body io.Reader = io.LimitReader(file, f.Size)
	if f.Size == 0 {
		body = http.NoBody
	}
	var out struct{ Path, Receipt string }
	// Never repeated by itself: the server would keep a second, renamed copy.
	err = c.send(ctx, "PUT", "/connections/"+url.PathEscape(conn)+"/upload?path="+url.QueryEscape(folder)+"&name="+url.QueryEscape(f.Rel),
		body, f.Size, "application/octet-stream", &out)
	if err != nil {
		var said *APIError
		it.Error, it.Unsure = err.Error(), !errors.As(err, &said) || said.Status >= 500
		return it
	}
	it.Remote, it.Receipt = out.Path, out.Receipt
	return it
}

// Send uploads the plan's files into folder of conn, one after the other, and
// reports each as soon as it is over, so no receipt is lost.
func (c *Client) Send(ctx context.Context, conn, folder string, p Plan, done func(Item)) {
	for _, f := range p.Files {
		if ctx.Err() != nil {
			return
		}
		done(c.upload(ctx, conn, folder, f))
	}
}
