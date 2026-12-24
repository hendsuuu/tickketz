package auth

import (
	"cmp"
	"context"
	"net/mail"
	"runtime"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"

	"tickketz/pkg/apperr"
)

const (
	bcryptCost = 12

	// Diperiksa saat email tidak terdaftar, supaya lama jawabannya sama dan orang
	// tidak bisa menebak email mana yang terdaftar.
	decoyHash = "$2a$12$3au7Fcwjxay0LNqsciqVQ..R.38ClZes6dNXB99dORV4FigyXMM7O" // #nosec G101 -- bukan rahasia
)

var (
	ErrInvalidEmail = apperr.Invalid("INVALID_EMAIL", "Alamat email tidak valid")
	ErrPasswordSize = apperr.Invalid("INVALID_PASSWORD", "Password harus 10 sampai 72 karakter")
	ErrPasswordWeak = apperr.Invalid("WEAK_PASSWORD", "Password ini terlalu mudah ditebak, pakai yang lain")

	// Menghitung bcrypt sengaja berat, jadi jumlah yang berjalan bersamaan dibatasi.
	slots = make(chan struct{}, max(runtime.NumCPU()/2, 2))
)

var common = strings.Fields(`
1234567890 0123456789 12345678910 0987654321 9876543210 1234567891 123456789a a123456789 123456789q q123456789
1111111111 0000000000 1122334455 1231231234 1212121212 123123123123 147258369 1472583690 789456123 7894561230
password12 password123 password1234 passw0rd123 password01 passwordku password321 mypassword 123password admin12345
administrator qwertyuiop qwerty1234 qwerty12345 qwerty123456 1q2w3e4r5t 1qaz2wsx3edc q1w2e3r4t5 zxcvbnm123 asdfghjkl1
asdfghjklz iloveyou123 iloveyou12 welcome123 letmein123 changeme123 indonesia1 indonesia123 indonesia45 jakarta123
sayangku123 bismillah1 bismillah123 rahasia123 katasandi1 katasandi123 tickketz123 konser12345 superman123 football123`)

func NormalizeEmail(raw string) (string, error) {
	email := strings.ToLower(strings.TrimSpace(raw))
	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Address != email || len(email) > 254 {
		return "", ErrInvalidEmail
	}
	local, domain, _ := strings.Cut(email, "@")
	if len(local) > 64 || !strings.Contains(domain, ".") || strings.HasSuffix(domain, ".invalid") || strings.ContainsAny(email, "\"\\ ") {
		return "", ErrInvalidEmail
	}
	for _, r := range email {
		if r > unicode.MaxASCII || unicode.IsControl(r) {
			return "", ErrInvalidEmail
		}
	}
	return email, nil
}

func CheckPassword(password, email string) error {
	// bcrypt hanya membaca 72 byte pertama, jadi yang lebih panjang ditolak.
	if utf8.RuneCountInString(password) < 10 || len(password) > 72 {
		return ErrPasswordSize
	}
	lower := strings.ToLower(password)
	if slices.Contains(common, lower) || lower == email || strings.Count(lower, lower[:1]) == len(lower) {
		return ErrPasswordWeak
	}
	return nil
}

func HashPassword(ctx context.Context, password string) (string, error) {
	if err := acquire(ctx); err != nil {
		return "", err
	}
	defer release()
	h, err := bcrypt.GenerateFromPassword([]byte(password), bcryptCost)
	return string(h), err
}

// VerifyPassword menerima hash kosong bila pengguna tidak ditemukan.
func VerifyPassword(ctx context.Context, hash, password string) (bool, error) {
	if err := acquire(ctx); err != nil {
		return false, err
	}
	defer release()
	err := bcrypt.CompareHashAndPassword([]byte(cmp.Or(hash, decoyHash)), []byte(password))
	return err == nil && hash != "", nil
}

func acquire(ctx context.Context) error {
	select {
	case slots <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func release() { <-slots }
