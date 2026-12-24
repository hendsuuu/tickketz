package auth

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

const (
	// Awalan __Host- membuat browser menolak cookie ini bila tidak Secure, bukan
	// untuk seluruh path, atau dipasang oleh subdomain lain.
	CookieName = "__Host-session"
	sessionTTL = 2 * time.Hour

	issuer = "tickketz"
)

var ErrNoSession = errors.New("tidak ada sesi yang sah")

type Role string

const (
	RoleBuyer     Role = "buyer"
	RoleAdmin     Role = "admin"
	RoleSimulated Role = "simulated"
)

type Session struct {
	ID        string
	UserID    uuid.UUID
	Role      Role
	ExpiresAt time.Time
}

type claims struct {
	Role Role `json:"role"`
	jwt.RegisteredClaims
}

type Sessions struct {
	secret []byte
	rdb    *redis.Client
}

func NewSessions(secret string, rdb *redis.Client) *Sessions {
	return &Sessions{secret: []byte(secret), rdb: rdb}
}

func (s *Sessions) Issue(userID uuid.UUID, role Role) (string, error) {
	now := time.Now()
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims{role, jwt.RegisteredClaims{
		Issuer: issuer, Audience: jwt.ClaimStrings{issuer}, Subject: userID.String(), ID: uuid.NewString(),
		IssuedAt: jwt.NewNumericDate(now), ExpiresAt: jwt.NewNumericDate(now.Add(sessionTTL)),
	}}).SignedString(s.secret)
}

func (s *Sessions) Parse(ctx context.Context, token string) (Session, error) {
	var c claims
	_, err := jwt.ParseWithClaims(token, &c, func(*jwt.Token) (any, error) { return s.secret, nil },
		jwt.WithValidMethods([]string{"HS256"}), jwt.WithIssuer(issuer), jwt.WithAudience(issuer), jwt.WithExpirationRequired())
	if err != nil {
		return Session{}, ErrNoSession
	}
	id, err := uuid.Parse(c.Subject)
	if err != nil || c.ID == "" {
		return Session{}, ErrNoSession
	}
	revoked, err := s.rdb.Exists(ctx, revokedKey(c.ID)).Result()
	if err != nil {
		return Session{}, fmt.Errorf("memeriksa sesi: %w", err)
	}
	if revoked > 0 {
		return Session{}, ErrNoSession
	}
	return Session{ID: c.ID, UserID: id, Role: c.Role, ExpiresAt: c.ExpiresAt.Time}, nil
}

// Revoke mencatat token yang logout, karena JWT sendiri tetap sah sampai habis masanya.
func (s *Sessions) Revoke(ctx context.Context, sess Session) error {
	left := time.Until(sess.ExpiresAt)
	if left <= 0 {
		return nil
	}
	return s.rdb.Set(ctx, revokedKey(sess.ID), 1, left).Err()
}

func revokedKey(id string) string { return "sess:revoked:" + id }

func SetCookie(w http.ResponseWriter, token string) {
	http.SetCookie(w, &http.Cookie{
		Name: CookieName, Value: token, Path: "/", MaxAge: int(sessionTTL.Seconds()),
		HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode,
	})
}

func ClearCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name: CookieName, Path: "/", MaxAge: -1,
		HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode,
	})
}
