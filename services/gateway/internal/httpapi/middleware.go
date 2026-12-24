package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"math"
	"net"
	"net/http"
	"net/netip"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"

	"tickketz/services/gateway/internal/auth"
	"tickketz/services/gateway/internal/ratelimit"
	"tickketz/services/gateway/internal/users"
)

var requestSeconds = promauto.NewHistogramVec(prometheus.HistogramOpts{
	Name:    "http_request_duration_seconds",
	Help:    "Lama request REST, per rute dan status.",
	Buckets: []float64{.005, .01, .025, .05, .1, .2, .3, .5, 1, 2.5, 5},
}, []string{"route", "status"})

var (
	limitAuth     = ratelimit.Rule{Name: "auth", Limit: 10, Window: time.Minute}
	limitAccount  = ratelimit.Rule{Name: "account", Limit: 20, Window: 15 * time.Minute}
	limitHold     = ratelimit.Rule{Name: "hold", Limit: 20, Window: time.Minute}
	limitWrite    = ratelimit.Rule{Name: "write", Limit: 120, Window: time.Minute}
	limitRead     = ratelimit.Rule{Name: "read", Limit: 300, Window: time.Minute, FailOpen: true}
	limitWebhook  = ratelimit.Rule{Name: "webhook", Limit: 300, Window: time.Minute, FailOpen: true}
	limitSimulate = ratelimit.Rule{Name: "simulate", Limit: 5, Window: 10 * time.Minute}
)

const (
	requestTimeout = 10 * time.Second // lebih lama dari batas 8 detik ke penyedia pembayaran
	// Redis yang mati tidak boleh menghabiskan waktu halaman yang bisa dibuka tanpanya.
	redisTimeout = time.Second
)

type access int

const (
	public access = iota
	buyer
	admin
)

type sessionKey struct{}

func sessionFrom(ctx context.Context) auth.Session {
	s, _ := ctx.Value(sessionKey{}).(auth.Session)
	return s
}

func userID(r *http.Request) string { return sessionFrom(r.Context()).UserID.String() }

func (a *API) guard(route string, need access, rule ratelimit.Rule, next http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
		defer cancel()
		r = r.WithContext(ctx)
		rec := &recorder{ResponseWriter: w, status: http.StatusOK}
		defer func() {
			if p := recover(); p != nil {
				slog.ErrorContext(r.Context(), "panic", "route", route, "panic", p, "stack", string(debug.Stack()))
				if !rec.wrote {
					writeError(rec, r, http.StatusInternalServerError, "INTERNAL", "Terjadi gangguan, coba lagi")
				}
			}
			elapsed := time.Since(start)
			requestSeconds.WithLabelValues(route, strconv.Itoa(rec.status)).Observe(elapsed.Seconds())
			slog.InfoContext(r.Context(), "request", "route", route, "status", rec.status, "ms", elapsed.Milliseconds())
		}()

		if !plainPath(r.URL.Path) {
			writeError(rec, r, http.StatusNotFound, "NOT_FOUND", "Alamat tidak ditemukan")
			return
		}

		sess, err := a.session(r)
		if err != nil && !errors.Is(err, auth.ErrNoSession) {
			slog.ErrorContext(r.Context(), "memeriksa sesi", "error", err)
			if need != public {
				writeError(rec, r, http.StatusServiceUnavailable, "UNAVAILABLE", "Layanan sedang sibuk, coba lagi")
				return
			}
		}
		loggedIn := err == nil
		if need != public && !loggedIn {
			writeError(rec, r, http.StatusUnauthorized, "UNAUTHENTICATED", "Silakan masuk dulu")
			return
		}

		subject := "ip:" + a.clientIP(r)
		if loggedIn && rule != limitAuth && rule != limitSimulate {
			subject = "user:" + sess.UserID.String()
		}
		if !a.allow(rec, r, rule, subject) {
			return
		}

		if need == admin {
			// Peran dibaca dari database, supaya admin yang dicabut haknya langsung ditolak.
			u, err := a.Users.ByID(r.Context(), sess.UserID)
			if err != nil && !errors.Is(err, users.ErrNotFound) {
				fail(rec, r, err)
				return
			}
			if err != nil || u.Role != auth.RoleAdmin {
				slog.WarnContext(r.Context(), "akses admin ditolak", "user_id", sess.UserID, "route", route)
				writeError(rec, r, http.StatusForbidden, "FORBIDDEN", "Kamu tidak punya akses ke sini")
				return
			}
		}

		r.Body = http.MaxBytesReader(rec, r.Body, maxBody)
		next(rec, r.WithContext(context.WithValue(ctx, sessionKey{}, sess)))
	})
}

// plainPath menolak byte nol, karakter kontrol, dan UTF-8 rusak. Semua id di API ini
// ASCII, sedangkan protobuf dan PostgreSQL menganggap byte semacam itu sebagai error.
func plainPath(path string) bool {
	for _, c := range path {
		if c <= ' ' || c > '~' {
			return false
		}
	}
	return true
}

func (a *API) allow(w http.ResponseWriter, r *http.Request, rule ratelimit.Rule, subject string) bool {
	ctx, cancel := context.WithTimeout(r.Context(), redisTimeout)
	defer cancel()
	ok, retry, err := a.Limiter.Allow(ctx, rule, subject)
	if err != nil {
		slog.ErrorContext(r.Context(), "rate limit", "error", err)
		if !ok {
			writeError(w, r, http.StatusServiceUnavailable, "UNAVAILABLE", "Layanan sedang sibuk, coba lagi")
		}
		return ok
	}
	if !ok {
		w.Header().Set("Retry-After", strconv.Itoa(max(int(math.Ceil(retry.Seconds())), 1)))
		writeError(w, r, http.StatusTooManyRequests, "RATE_LIMITED", "Terlalu banyak permintaan, tunggu sebentar")
	}
	return ok
}

func (a *API) session(r *http.Request) (auth.Session, error) {
	cookie, err := r.Cookie(auth.CookieName)
	if err != nil {
		return auth.Session{}, auth.ErrNoSession
	}
	ctx, cancel := context.WithTimeout(r.Context(), redisTimeout)
	defer cancel()
	return a.Sessions.Parse(ctx, cookie.Value)
}

// clientIP hanya mempercayai X-Forwarded-For dari proxy kita sendiri.
func (a *API) clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	addr, err := netip.ParseAddr(host)
	if err != nil {
		return "tidak-dikenal"
	}
	addr = addr.Unmap()
	if slices.ContainsFunc(a.TrustedProxies, func(p netip.Prefix) bool { return p.Contains(addr) }) {
		values := r.Header.Values("X-Forwarded-For")
		if len(values) > 0 {
			parts := strings.Split(values[len(values)-1], ",")
			if forwarded, err := netip.ParseAddr(strings.TrimSpace(parts[len(parts)-1])); err == nil {
				addr = forwarded.Unmap()
			}
		}
	}
	if addr.Is6() { // satu pelanggan IPv6 biasanya memegang seluruh /64
		if prefix, err := addr.WithZone("").Prefix(64); err == nil {
			return prefix.String()
		}
	}
	return addr.String()
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cache-Control", "no-store")
		h.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
		next.ServeHTTP(w, r)
	})
}

type recorder struct {
	http.ResponseWriter
	status int
	wrote  bool
}

func (r *recorder) WriteHeader(code int) {
	if !r.wrote {
		r.status, r.wrote = code, true
	}
	r.ResponseWriter.WriteHeader(code)
}

func (r *recorder) Write(b []byte) (int, error) {
	r.wrote = true
	return r.ResponseWriter.Write(b)
}

func (r *recorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }
