package connections_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ugurunaldi-rgb/project-sync/connections"
	"github.com/ugurunaldi-rgb/project-sync/provider"
	"github.com/ugurunaldi-rgb/project-sync/provider/memory"
)

// fakeKMS speaks the AWS KMS JSON protocol for Encrypt and Decrypt. Its
// "ciphertext" is reversible but checks the key and encryption context.
func fakeKMS(t *testing.T, keyARN string) (*httptest.Server, *int) {
	calls := new(int)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*calls++
		var in struct {
			KeyId             string
			Plaintext         []byte
			CiphertextBlob    []byte
			EncryptionContext map[string]string
		}
		_ = json.NewDecoder(r.Body).Decode(&in)
		w.Header().Set("Content-Type", "application/x-amz-json-1.1")
		if in.KeyId != keyARN || in.EncryptionContext["app"] != "project-sync" {
			w.WriteHeader(400)
			w.Write([]byte(`{"__type":"AccessDeniedException","message":"denied"}`))
			return
		}
		switch r.Header.Get("X-Amz-Target") {
		case "TrentService.Encrypt":
			json.NewEncoder(w).Encode(map[string]any{"KeyId": keyARN, "CiphertextBlob": append([]byte("wrapped:"), in.Plaintext...)})
		case "TrentService.Decrypt":
			json.NewEncoder(w).Encode(map[string]any{"KeyId": keyARN, "Plaintext": bytes.TrimPrefix(in.CiphertextBlob, []byte("wrapped:"))})
		default:
			w.WriteHeader(400)
		}
	}))
	t.Cleanup(srv.Close)
	return srv, calls
}

func TestKMSEncryptionKey(t *testing.T) {
	const arn = "arn:aws:kms:eu-central-1:123456789012:key/1234abcd-12ab-34cd-56ef-1234567890ab"
	bad := []connections.Input{
		{Kind: connections.EncKey, Meta: map[string]string{"kms_key_arn": "nope"}},
		{Kind: connections.EncKey, Meta: map[string]string{"kms_key_arn": arn}, Secret: connections.Secret{EncryptionKey: strings.Repeat("A", 44)}},
		{Kind: connections.EncKey, Meta: map[string]string{"kms_key_arn": arn}, Secret: connections.Secret{AccessKeyID: "AKIA"}},
	}
	for _, in := range bad {
		if connections.Validate(in) == nil {
			t.Fatalf("accepted %+v", in)
		}
	}
	m, _ := setup(t)
	ctx := context.Background()
	srv, calls := fakeKMS(t, arn)
	m.KMSEndpoint = srv.URL
	c, err := m.Create(ctx, connections.Input{Name: name(t), Kind: connections.EncKey, Meta: map[string]string{"kms_key_arn": arn},
		Secret: connections.Secret{AccessKeyID: "AKIAEXAMPLEKEY1234", SecretAccessKey: "x"}}, "admin@x")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = m.DB.DeleteConnection(ctx, c.ID) })
	if c.Meta["account"] != "KMS "+arn {
		t.Fatalf("meta = %v", c.Meta)
	}
	k, err := m.Key(ctx, c.ID)
	if err != nil || k.KMS == nil || k.Local != nil {
		t.Fatalf("key = %+v, %v", k, err)
	}
	inner := memory.New()
	st, _ := k.Open(inner)
	for _, f := range []string{"a", "b", "c"} {
		if _, err := st.Put(ctx, f, strings.NewReader("secret "+f), provider.PutMeta{Size: -1}); err != nil {
			t.Fatal(err)
		}
	}
	k2, _ := m.Key(ctx, c.ID)
	rd, _ := k2.Open(inner)
	rc, _, err := rd.Get(ctx, "b", nil)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := io.ReadAll(rc)
	rc.Close()
	if string(got) != "secret b" {
		t.Fatalf("got %q", got)
	}
	if *calls != 2 {
		t.Fatalf("KMS calls = %d, want 1 Encrypt + 1 Decrypt", *calls)
	}
}
