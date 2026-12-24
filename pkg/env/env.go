// Package env membaca konfigurasi dan mengumpulkan semua kesalahannya sekaligus,
// sehingga service menolak jalan dengan konfigurasi rusak.
package env

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"time"
)

type Loader struct{ errs []error }

func (l *Loader) String(name string) string {
	v := os.Getenv(name)
	if v == "" {
		l.Fail("%s wajib diisi", name)
	}
	return v
}

func (l *Loader) Secret(name string) string {
	v := l.String(name)
	if v != "" && len(v) < 24 {
		l.Fail("%s minimal 24 karakter", name)
	}
	return v
}

func (l *Loader) Int(name string, fallback, low, high int) int {
	raw := os.Getenv(name)
	if raw == "" {
		return fallback
	}
	v, err := strconv.Atoi(raw)
	if err != nil || v < low || v > high {
		l.Fail("%s harus angka antara %d dan %d", name, low, high)
	}
	return v
}

func (l *Loader) Duration(name string, fallback time.Duration) time.Duration {
	raw := os.Getenv(name)
	if raw == "" {
		return fallback
	}
	v, err := time.ParseDuration(raw)
	if err != nil || v <= 0 {
		l.Fail("%s harus durasi positif, misalnya 5m", name)
	}
	return v
}

func (l *Loader) Fail(format string, args ...any) {
	l.errs = append(l.errs, fmt.Errorf(format, args...))
}

func (l *Loader) Err() error {
	if len(l.errs) == 0 {
		return nil
	}
	return fmt.Errorf("konfigurasi tidak valid: %w", errors.Join(l.errs...))
}
