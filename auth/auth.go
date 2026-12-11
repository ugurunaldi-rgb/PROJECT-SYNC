// Package auth holds the security primitives for panel users: argon2id
// password hashes, RFC 6238 TOTP codes, AES-GCM sealing of TOTP secrets and
// random session tokens. Roles and permissions are defined here too.
package auth

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"golang.org/x/crypto/argon2"
)

// ---- passwords ----

const (
	argonTime    = 2
	argonMemory  = 64 << 10 // KiB
	argonThreads = 2
	argonKeyLen  = 32
	MinPassword  = 12
)

// HashPassword returns an encoded argon2id hash ($argon2id$v=19$m=..,t=..,p=..$salt$key).
func HashPassword(pw string) (string, error) {
	if len([]rune(pw)) < MinPassword {
		return "", fmt.Errorf("password must be at least %d characters", MinPassword)
	}
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key := argon2.IDKey([]byte(pw), salt, argonTime, argonMemory, argonThreads, argonKeyLen)
	b64 := base64.RawStdEncoding
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version, argonMemory, argonTime, argonThreads,
		b64.EncodeToString(salt), b64.EncodeToString(key)), nil
}

// dummyHash makes a missing user cost as much time as a wrong password.
var dummyHash, _ = HashPassword("dummy-password-for-timing")

// CheckPassword reports whether pw matches the encoded hash ("" = unknown user).
func CheckPassword(encoded, pw string) bool {
	if encoded == "" {
		encoded = dummyHash
		pw += "\x00" // never matches
	}
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false
	}
	var m uint32
	var t uint32
	var p uint8
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &m, &t, &p); err != nil {
		return false
	}
	b64 := base64.RawStdEncoding
	salt, err1 := b64.DecodeString(parts[4])
	want, err2 := b64.DecodeString(parts[5])
	if err1 != nil || err2 != nil {
		return false
	}
	got := argon2.IDKey([]byte(pw), salt, t, m, p, uint32(len(want)))
	return subtle.ConstantTimeCompare(got, want) == 1
}

// ---- TOTP (RFC 6238: SHA-1, 30 s, 6 digits) ----

const totpStep = 30

// NewTOTPSecret returns a random base32 secret (160 bits).
func NewTOTPSecret() string {
	b := make([]byte, 20)
	_, _ = rand.Read(b)
	return base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(b)
}

// TOTPURI is the otpauth:// URI authenticator apps import (as QR or link).
func TOTPURI(issuer, account, secret string) string {
	v := url.Values{"secret": {secret}, "issuer": {issuer}, "algorithm": {"SHA1"}, "digits": {"6"}, "period": {"30"}}
	return "otpauth://totp/" + url.PathEscape(issuer+":"+account) + "?" + v.Encode()
}

func hotp(secret string, counter uint64) (string, error) {
	key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(strings.ToUpper(strings.TrimRight(secret, "=")))
	if err != nil {
		return "", err
	}
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], counter)
	mac := hmac.New(sha1.New, key)
	mac.Write(msg[:])
	sum := mac.Sum(nil)
	off := sum[len(sum)-1] & 0x0f
	code := binary.BigEndian.Uint32(sum[off:off+4]) & 0x7fffffff
	return fmt.Sprintf("%06d", code%1_000_000), nil
}

// TOTPCode returns the code for time t (used by tests and tooling).
func TOTPCode(secret string, t time.Time) (string, error) {
	return hotp(secret, uint64(t.Unix()/totpStep))
}

// VerifyTOTP accepts the code for the current step or one step either side and
// returns the matched step. Steps at or before lastStep are rejected (replay).
func VerifyTOTP(secret, code string, now time.Time, lastStep int64) (int64, bool) {
	code = strings.ReplaceAll(strings.TrimSpace(code), " ", "")
	if len(code) != 6 {
		return 0, false
	}
	cur := now.Unix() / totpStep
	for _, s := range []int64{cur - 1, cur, cur + 1} {
		if s <= lastStep {
			continue
		}
		want, err := hotp(secret, uint64(s))
		if err == nil && subtle.ConstantTimeCompare([]byte(want), []byte(code)) == 1 {
			return s, true
		}
	}
	return 0, false
}

// ---- sealing secrets at rest ----

// Box encrypts small secrets (TOTP keys) with AES-256-GCM.
type Box struct{ aead cipher.AEAD }

// NewBox derives the TOTP key from a server secret of at least 32 characters.
func NewBox(serverSecret string) (*Box, error) { return NewBoxFor(serverSecret, "totp") }

// NewBoxFor derives a separate key per purpose ("totp", "connections"), so a
// value sealed for one purpose cannot be opened as another.
func NewBoxFor(serverSecret, purpose string) (*Box, error) {
	if len(serverSecret) < 32 {
		return nil, errors.New("CLOUDSYNC_SECRET_KEY must be at least 32 characters")
	}
	key := sha256.Sum256([]byte("cloudsync-" + purpose + ":" + serverSecret))
	block, err := aes.NewCipher(key[:])
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &Box{aead: aead}, nil
}

func (b *Box) Seal(plain string) string { return b.SealAD(plain, "") }

func (b *Box) Open(sealed string) (string, error) { return b.OpenAD(sealed, "") }

// SealAD seals plain bound to ad: OpenAD succeeds only with the same ad (e.g. the
// owning record's name), so ciphertext moved to another record does not open.
func (b *Box) SealAD(plain, ad string) string {
	nonce := make([]byte, b.aead.NonceSize())
	_, _ = rand.Read(nonce)
	return base64.RawStdEncoding.EncodeToString(b.aead.Seal(nonce, nonce, []byte(plain), adBytes(ad)))
}

func (b *Box) OpenAD(sealed, ad string) (string, error) {
	raw, err := base64.RawStdEncoding.DecodeString(sealed)
	if err != nil || len(raw) < b.aead.NonceSize() {
		return "", errors.New("bad sealed value")
	}
	n := b.aead.NonceSize()
	plain, err := b.aead.Open(nil, raw[:n], raw[n:], adBytes(ad))
	if err != nil {
		return "", errors.New("sealed value does not open (wrong CLOUDSYNC_SECRET_KEY or record)")
	}
	return string(plain), nil
}

func adBytes(ad string) []byte {
	if ad == "" {
		return nil
	}
	return []byte(ad)
}

// ---- sessions ----

// NewToken returns a random session token and the hash to store.
func NewToken() (token, hash string) {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	token = base64.RawURLEncoding.EncodeToString(b)
	return token, HashToken(token)
}

// HashToken is how session tokens are stored (never in clear).
func HashToken(token string) string {
	h := sha256.Sum256([]byte(token))
	return base64.RawStdEncoding.EncodeToString(h[:])
}

// ---- roles ----

type Role string

const (
	Admin    Role = "admin"    // everything, including users and deletes
	Operator Role = "operator" // create/update pairs and run them
	Viewer   Role = "viewer"   // read only
)

func ParseRole(s string) (Role, error) {
	switch r := Role(s); r {
	case Admin, Operator, Viewer:
		return r, nil
	}
	return "", fmt.Errorf("role must be admin, operator or viewer")
}

// Can reports whether role r may perform action.
func (r Role) Can(action Action) bool {
	switch action {
	case Read:
		return r == Admin || r == Operator || r == Viewer
	case Operate:
		return r == Admin || r == Operator
	case Manage:
		return r == Admin
	}
	return false
}

type Action int

const (
	Read    Action = iota // list pairs, runs
	Operate               // create/update/pause pairs, queue runs
	Manage                // delete pairs, manage users, read audit log
)
