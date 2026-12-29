// Package gphotos reads what a person picked in Google's own photo picker
// (Google Photos Picker API). It is a source only: Google lets an app see the
// picked items and nothing else, and write nothing.
//
// Google gives no file size, leaves the place a photo was taken out of the
// copy, and re-encodes videos.
package gphotos

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/ugurunaldi-rgb/project-sync/provider"
)

const api = "https://photospicker.googleapis.com/v1"

// Store is one picking session. The client must sign requests: the picker
// wants the token also on the download addresses.
type Store struct {
	hc      *http.Client
	base    string
	session string // "" = nothing was picked yet

	mu    sync.Mutex
	items []item
	at    time.Time
}

// New returns the store of session. base replaces Google's address in tests.
func New(hc *http.Client, base, session string) *Store {
	if base == "" {
		base = api
	}
	return &Store{hc: hc, base: strings.TrimRight(base, "/"), session: session}
}

type item struct {
	ID      string    `json:"id"`
	Created time.Time `json:"createTime"`
	Type    string    `json:"type"`
	File    struct {
		URL  string `json:"baseUrl"`
		Mime string `json:"mimeType"`
		Name string `json:"filename"`
		Meta struct {
			Video struct {
				Status string `json:"processingStatus"`
			} `json:"videoMetadata"`
		} `json:"mediaFileMetadata"`
	} `json:"mediaFile"`
	name string // unique in the session
}

// Session is what Google says about one picking session.
type Session struct {
	ID        string `json:"id"`
	PickerURI string `json:"pickerUri"`
	Picked    bool   `json:"mediaItemsSet"`
}

// NewSession starts a session. PickerURI is where the person picks.
func (s *Store) NewSession(ctx context.Context) (Session, error) {
	var out Session
	err := s.call(ctx, http.MethodPost, "/sessions", strings.NewReader("{}"), &out)
	return out, err
}

// Session reads the store's session.
func (s *Store) Session(ctx context.Context) (Session, error) {
	var out Session
	err := s.call(ctx, http.MethodGet, "/sessions/"+url.PathEscape(s.session), nil, &out)
	return out, err
}

func (s *Store) call(ctx context.Context, method, p string, body io.Reader, out any) error {
	req, err := http.NewRequestWithContext(ctx, method, s.base+p, body)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := s.hc.Do(req)
	if err != nil {
		return fmt.Errorf("%w: Google Photos: %v", provider.ErrRetryable, err)
	}
	defer resp.Body.Close()
	if err := status(resp); err != nil {
		return err
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

func status(resp *http.Response) error {
	var class error
	switch {
	case resp.StatusCode < 300:
		return nil
	case resp.StatusCode == http.StatusUnauthorized:
		class = provider.ErrAuthExpired
	case resp.StatusCode == http.StatusNotFound:
		class = provider.ErrNotFound
	case resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500:
		class = provider.ErrRetryable
	default:
		class = provider.ErrFatal
	}
	msg, _ := io.ReadAll(io.LimitReader(resp.Body, 300))
	return fmt.Errorf("%w: Google Photos answered %s: %s", class, resp.Status, msg)
}

// picked lists the session's items. Their download addresses live 60 minutes,
// so the list is read again before that.
func (s *Store) picked(ctx context.Context) ([]item, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.session == "" {
		return nil, nil
	}
	if s.items != nil && time.Since(s.at) < 45*time.Minute {
		return s.items, nil
	}
	// Google refuses the list of a session nobody has picked in yet, and
	// forgets old sessions: both are "nothing picked".
	ses, err := s.Session(ctx)
	if errors.Is(err, provider.ErrNotFound) || (err == nil && !ses.Picked) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	all, token, at := []item{}, "", time.Now()
	for {
		var page struct {
			Items []item `json:"mediaItems"`
			Next  string `json:"nextPageToken"`
		}
		q := url.Values{"sessionId": {s.session}, "pageSize": {"100"}}
		if token != "" {
			q.Set("pageToken", token)
		}
		if err := s.call(ctx, http.MethodGet, "/mediaItems?"+q.Encode(), nil, &page); err != nil {
			return nil, err
		}
		all = append(all, page.Items...)
		if token = page.Next; token == "" {
			break
		}
	}
	name(all)
	s.items, s.at = all, at
	return all, nil
}

// name gives every item its own file name; the same items always get the same.
func name(all []item) {
	sort.Slice(all, func(i, j int) bool {
		if !all[i].Created.Equal(all[j].Created) {
			return all[i].Created.Before(all[j].Created)
		}
		return all[i].ID < all[j].ID
	})
	taken := map[string]bool{}
	for i := range all {
		n := strings.Map(func(r rune) rune {
			if r == '/' || r == '\\' || r < ' ' {
				return '_'
			}
			return r
		}, all[i].File.Name)
		if n == "" || n == "." || n == ".." {
			n = "photo"
		}
		ext := path.Ext(n)
		stem, try := strings.TrimSuffix(n, ext), n
		for k := 2; taken[strings.ToLower(try)]; k++ {
			try = fmt.Sprintf("%s (%d)%s", stem, k, ext)
		}
		taken[strings.ToLower(try)] = true
		all[i].name = try
	}
}

func object(it item) provider.Object {
	return provider.Object{ID: it.ID, Path: it.name, Size: -1, ModTime: it.Created, ETag: it.ID}
}

func (s *Store) Capabilities() provider.Caps { return provider.Caps{ReportsModTime: true} }

func (s *Store) List(ctx context.Context, prefix, _ string) (provider.Page, error) {
	all, err := s.picked(ctx)
	if err != nil {
		return provider.Page{}, err
	}
	var page provider.Page
	for _, it := range all {
		if strings.HasPrefix(it.name, prefix) {
			page.Objects = append(page.Objects, object(it))
		}
	}
	return page, nil
}

func (s *Store) find(ctx context.Context, p string) (item, error) {
	all, err := s.picked(ctx)
	if err != nil {
		return item{}, err
	}
	for _, it := range all {
		if it.name == p {
			return it, nil
		}
	}
	return item{}, provider.ErrNotFound
}

func (s *Store) Stat(ctx context.Context, p string) (provider.Object, error) {
	it, err := s.find(ctx, p)
	if err != nil {
		return provider.Object{}, err
	}
	return object(it), nil
}

func (s *Store) Get(ctx context.Context, p string, rng *provider.Range) (io.ReadCloser, provider.Object, error) {
	it, err := s.find(ctx, p)
	if err != nil {
		return nil, provider.Object{}, err
	}
	// "=d" is the original photo, "=dv" the video.
	suffix := "=d"
	if it.Type == "VIDEO" {
		suffix = "=dv"
		switch st := it.File.Meta.Video.Status; st {
		case "", "READY":
		case "FAILED":
			return nil, provider.Object{}, fmt.Errorf("%w: Google Photos could not process the video %s", provider.ErrUnsupported, p)
		default:
			s.mu.Lock()
			s.items = nil // the status is part of the list: ask again next time
			s.mu.Unlock()
			return nil, provider.Object{}, fmt.Errorf("%w: Google Photos is still preparing the video %s; try again later", provider.ErrRetryable, p)
		}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, it.File.URL+suffix, nil)
	if err != nil {
		return nil, provider.Object{}, err
	}
	if rng != nil && (rng.Offset > 0 || rng.Length > 0) {
		end := ""
		if rng.Length > 0 {
			end = fmt.Sprint(rng.Offset + rng.Length - 1)
		}
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-%s", rng.Offset, end))
	}
	resp, err := s.hc.Do(req)
	if err != nil {
		return nil, provider.Object{}, fmt.Errorf("%w: Google Photos: %v", provider.ErrRetryable, err)
	}
	if err := status(resp); err != nil {
		resp.Body.Close()
		return nil, provider.Object{}, err
	}
	if err := provider.CheckRange(resp, rng); err != nil {
		return nil, provider.Object{}, err
	}
	// Listing tells no size, the download does: some clouds need it up front.
	o := object(it)
	if rng == nil {
		o.Size = resp.ContentLength // -1 if Google does not say
	}
	return resp.Body, o, nil
}

func (s *Store) Put(context.Context, string, io.Reader, provider.PutMeta) (provider.Object, error) {
	return provider.Object{}, provider.ErrUnsupported
}
func (s *Store) Delete(context.Context, string, string) error { return provider.ErrUnsupported }
func (s *Store) Move(context.Context, string, string) (provider.Object, error) {
	return provider.Object{}, provider.ErrUnsupported
}
func (s *Store) Changes(context.Context, string) (provider.ChangeSet, string, error) {
	return provider.ChangeSet{}, "", provider.ErrUnsupported
}
