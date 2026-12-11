package auth

import (
	"strings"
	"testing"
	"time"
)

func TestPassword(t *testing.T) {
	if _, err := HashPassword("short"); err == nil {
		t.Fatal("short password accepted")
	}
	h, err := HashPassword("correct horse battery")
	if err != nil || !strings.HasPrefix(h, "$argon2id$") {
		t.Fatal(h, err)
	}
	if !CheckPassword(h, "correct horse battery") || CheckPassword(h, "correct horse batterY") || CheckPassword("", "x") {
		t.Fatal("check mismatch")
	}
}

// RFC 6238 appendix B vectors (SHA-1, secret "12345678901234567890").
func TestTOTPVectors(t *testing.T) {
	secret := "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ"
	for ts, want := range map[int64]string{59: "287082", 1111111109: "081804", 1234567890: "005924", 2000000000: "279037"} {
		got, err := TOTPCode(secret, time.Unix(ts, 0))
		if err != nil || got != want {
			t.Fatalf("t=%d: %s, want %s (%v)", ts, got, want, err)
		}
	}
}

func TestVerifyTOTPWindowAndReplay(t *testing.T) {
	s := NewTOTPSecret()
	now := time.Unix(1_800_000_000, 0)
	prev, _ := TOTPCode(s, now.Add(-30*time.Second))
	step, ok := VerifyTOTP(s, prev, now, 0)
	if !ok {
		t.Fatal("previous step rejected")
	}
	if _, ok := VerifyTOTP(s, prev, now, step); ok {
		t.Fatal("replay accepted")
	}
	old, _ := TOTPCode(s, now.Add(-2*time.Minute))
	if _, ok := VerifyTOTP(s, old, now, 0); ok {
		t.Fatal("stale code accepted")
	}
	if !strings.HasPrefix(TOTPURI("PROJECT SYNC", "a@b.c", s), "otpauth://totp/") {
		t.Fatal("uri")
	}
}

func TestBox(t *testing.T) {
	if _, err := NewBox("short"); err == nil {
		t.Fatal("short key accepted")
	}
	b, _ := NewBox(strings.Repeat("k", 32))
	sealed := b.Seal("SECRET")
	if strings.Contains(sealed, "SECRET") {
		t.Fatal("not encrypted")
	}
	if got, err := b.Open(sealed); err != nil || got != "SECRET" {
		t.Fatal(got, err)
	}
	other, _ := NewBox(strings.Repeat("x", 32))
	if _, err := other.Open(sealed); err == nil {
		t.Fatal("opened with wrong key")
	}
}

func TestRoles(t *testing.T) {
	if !Viewer.Can(Read) || Viewer.Can(Operate) || !Operator.Can(Operate) || Operator.Can(Manage) || !Admin.Can(Manage) {
		t.Fatal("role matrix")
	}
}
