package api

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/ugurunaldi-rgb/project-sync/provider"
	"github.com/ugurunaldi-rgb/project-sync/state/pgstate"
)

// A receipt is what an upload answers with so that the sender can take it back
// ("recall"). It is sealed: nobody can write one for a file they did not send.
type receipt struct {
	Org  int64  `json:"o"`
	By   string `json:"b"`
	Conn string `json:"c"`
	Path string `json:"p"`
	Size int64  `json:"s"`
	ETag string `json:"e"`

	HashType provider.HashType `json:"t,omitempty"`
	Hash     string            `json:"h,omitempty"`
}

// sameAs reports whether o is still the file that was sent. A provider may
// change the version by itself; then the content hash decides.
func (rc receipt) sameAs(o provider.Object) bool {
	if o.Size != rc.Size {
		return false
	}
	return o.ETag == rc.ETag || rc.Hash != "" && o.Hashes[rc.HashType] == rc.Hash
}

const receiptUse = "upload-receipt" // so no other sealed value passes for one

// newReceipt seals what the provider now reports about the uploaded file; ""
// when the server cannot seal or the file cannot be looked at (no recall then).
func (s *Server) newReceipt(r *http.Request, conn, path string, dst provider.Provider, key string) string {
	if s.Box == nil {
		return ""
	}
	o, err := dst.Stat(r.Context(), key)
	if err != nil || o.ETag == "" {
		return ""
	}
	rc := receipt{Org: pgstate.OrgOf(r.Context()), By: actorOf(r), Conn: conn, Path: path, Size: o.Size, ETag: o.ETag}
	for _, t := range []provider.HashType{provider.HashSHA256, provider.HashSHA1, provider.HashQuickXor, provider.HashMD5} {
		if h := o.Hashes[t]; h != "" {
			rc.HashType, rc.Hash = t, h
			break
		}
	}
	b, _ := json.Marshal(rc)
	return s.Box.SealAD(string(b), receiptUse)
}

// recallUpload deletes a file the caller sent, if it is still as it was sent.
func (s *Server) recallUpload(w http.ResponseWriter, r *http.Request) {
	if !s.conns(w) {
		return
	}
	if s.Box == nil {
		fail(w, http.StatusServiceUnavailable, "taking back is not configured on this server")
		return
	}
	var in struct {
		Receipt string `json:"receipt"`
	}
	if !decodeInto(w, r, &in) {
		return
	}
	var rc receipt
	plain, err := s.Box.OpenAD(in.Receipt, receiptUse)
	if err != nil || json.Unmarshal([]byte(plain), &rc) != nil {
		fail(w, http.StatusBadRequest, "this receipt is not valid")
		return
	}
	if rc.Org != pgstate.OrgOf(r.Context()) || rc.By != actorOf(r) {
		fail(w, http.StatusForbidden, "only the person who sent a file can take it back")
		return
	}
	at := place{Connection: rc.Conn, Path: rc.Path}
	f, ok := s.openFile(w, r, at, pgstate.AccessWrite)
	if !ok {
		return
	}
	changed := func() { fail(w, http.StatusConflict, "the file changed, so nothing was deleted") }
	if !rc.sameAs(f.obj) {
		changed()
		return
	}
	synced, err := s.syncsDeletions(r.Context(), at, false)
	if err != nil {
		s.internal(w, err)
		return
	}
	if synced {
		fail(w, http.StatusConflict, "a sync carries deletions from this folder to another, so nothing was deleted")
		return
	}
	if err := f.pr.Delete(r.Context(), f.rel, f.obj.ETag); err != nil {
		if errors.Is(err, provider.ErrConflict) {
			changed()
			return
		}
		s.openOK(w, err)
		return
	}
	s.audit1(r, "upload.recall", rc.Conn+":/"+rc.Path)
	writeJSON(w, 200, map[string]any{})
}
