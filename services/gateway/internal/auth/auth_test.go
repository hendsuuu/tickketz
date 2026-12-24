package auth

import (
	"encoding/base64"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"

	"tickketz/pkg/testkit"
)

func TestNormalizeEmail(t *testing.T) {
	if got, err := NormalizeEmail("  Pembeli@Example.Test "); err != nil || got != "pembeli@example.test" {
		t.Fatalf("%q (%v)", got, err)
	}
	for _, bad := range []string{"", "tanpa-at", "a@b", "a@b.test\r\nBcc: c@d.test", "Nama <a@b.test>", "a b@c.test", "x@simulasi.invalid", "é@b.test", strings.Repeat("a", 65) + "@b.test"} {
		if got, err := NormalizeEmail(bad); err == nil {
			t.Errorf("%q diterima sebagai %q", bad, got)
		}
	}
}

func TestCheckPassword(t *testing.T) {
	for p, want := range map[string]error{
		"kereta malam ke solo":   nil,
		"pendek":                 ErrPasswordSize,
		strings.Repeat("ab", 37): ErrPasswordSize,
		"Password123":            ErrPasswordWeak,
		"zzzzzzzzzzzz":           ErrPasswordWeak,
		"aku@contoh.test":        ErrPasswordWeak,
	} {
		if err := CheckPassword(p, "aku@contoh.test"); !errors.Is(err, want) {
			t.Errorf("%q: %v, seharusnya %v", p, err, want)
		}
	}
}

func TestVerifyPassword(t *testing.T) {
	if cost, err := bcrypt.Cost([]byte(decoyHash)); err != nil || cost != bcryptCost {
		t.Fatalf("hash umpan lebih cepat diperiksa daripada hash asli: %d (%v)", cost, err)
	}
	hash, err := HashPassword(t.Context(), "kereta malam ke solo")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		hash, password string
		want           bool
	}{
		{hash, "kereta malam ke solo", true},
		{hash, "kereta malam ke Solo", false},
		{hash, strings.Repeat("x", 100), false},
		{"", "bukan password siapa pun", false}, // cocok dengan hash umpan, tetap ditolak
		{"!", "apa saja", false},                // akun simulasi tidak punya password
	} {
		if got, err := VerifyPassword(t.Context(), c.hash, c.password); err != nil || got != c.want {
			t.Errorf("hash %.10q password %.20q: %v (%v)", c.hash, c.password, got, err)
		}
	}
}

func TestSesi(t *testing.T) {
	s := NewSessions("rahasia-untuk-uji-saja-1234567890", testkit.Redis(t))
	user := uuid.New()
	token, err := s.Issue(user, RoleBuyer)
	if err != nil {
		t.Fatal(err)
	}
	sess, err := s.Parse(t.Context(), token)
	if err != nil || sess.UserID != user || sess.Role != RoleBuyer {
		t.Fatalf("%+v (%v)", sess, err)
	}

	parts := strings.Split(token, ".")
	payload, _ := base64.RawURLEncoding.DecodeString(parts[1])
	admin := base64.RawURLEncoding.EncodeToString([]byte(strings.Replace(string(payload), "buyer", "admin", 1)))
	noneHeader := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"none","typ":"JWT"}`))
	sign := func(method jwt.SigningMethod, secret string, c claims) string {
		out, err := jwt.NewWithClaims(method, c).SignedString([]byte(secret))
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	valid := claims{RoleAdmin, jwt.RegisteredClaims{Issuer: issuer, Audience: jwt.ClaimStrings{issuer}, Subject: user.String(), ID: "x", ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour))}}
	expired, eternal, foreign := valid, valid, valid
	expired.ExpiresAt = jwt.NewNumericDate(time.Now().Add(-time.Minute))
	eternal.ExpiresAt = nil
	foreign.Issuer = "lain"
	const secret = "rahasia-untuk-uji-saja-1234567890"
	for name, bad := range map[string]string{
		"isi diubah":       parts[0] + "." + admin + "." + parts[2],
		"alg none":         noneHeader + "." + admin + ".",
		"rahasia lain":     sign(jwt.SigningMethodHS256, "rahasia-lain", valid),
		"algoritma lain":   sign(jwt.SigningMethodHS512, secret, valid),
		"kedaluwarsa":      sign(jwt.SigningMethodHS256, secret, expired),
		"tanpa masa aktif": sign(jwt.SigningMethodHS256, secret, eternal),
		"penerbit lain":    sign(jwt.SigningMethodHS256, secret, foreign),
		"kosong":           "",
		"bukan token":      "abc",
	} {
		if _, err := s.Parse(t.Context(), bad); !errors.Is(err, ErrNoSession) {
			t.Errorf("%s diterima (%v)", name, err)
		}
	}

	if err := s.Revoke(t.Context(), sess); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Parse(t.Context(), token); !errors.Is(err, ErrNoSession) {
		t.Fatalf("token masih berlaku setelah logout: %v", err)
	}
}
