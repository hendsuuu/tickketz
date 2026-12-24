package httpapi

import (
	"errors"
	"log/slog"
	"net/http"

	"tickketz/services/gateway/internal/auth"
	"tickketz/services/gateway/internal/users"
)

type credentials struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type userJSON struct {
	ID    string    `json:"id"`
	Email string    `json:"email"`
	Role  auth.Role `json:"role"`
}

func toUserJSON(u users.User) userJSON {
	return userJSON{ID: u.ID.String(), Email: u.Email, Role: u.Role}
}

func (a *API) register(w http.ResponseWriter, r *http.Request) {
	var req credentials
	if !readJSON(w, r, &req) {
		return
	}
	email, err := auth.NormalizeEmail(req.Email)
	if err == nil {
		err = auth.CheckPassword(req.Password, email)
	}
	if err != nil {
		fail(w, r, err)
		return
	}
	hash, err := auth.HashPassword(r.Context(), req.Password)
	if err != nil {
		fail(w, r, err)
		return
	}
	u, err := a.Users.Create(r.Context(), email, hash)
	if err != nil {
		fail(w, r, err)
		return
	}
	slog.InfoContext(r.Context(), "akun dibuat", "user_id", u.ID)
	a.startSession(w, r, http.StatusCreated, u)
}

func (a *API) login(w http.ResponseWriter, r *http.Request) {
	var req credentials
	if !readJSON(w, r, &req) {
		return
	}
	// Alamat yang formatnya salah tetap dijawab sama seperti password salah.
	email, err := auth.NormalizeEmail(req.Email)
	if err != nil {
		email = ""
	}
	// Batas per akun menahan tebakan password yang datang dari banyak alamat IP.
	if email != "" && !a.allow(w, r, limitAccount, email) {
		return
	}
	u, err := a.Users.ByEmail(r.Context(), email)
	if err != nil && !errors.Is(err, users.ErrNotFound) {
		fail(w, r, err)
		return
	}
	ok, err := auth.VerifyPassword(r.Context(), u.PasswordHash, req.Password)
	if err != nil {
		fail(w, r, err)
		return
	}
	if !ok {
		slog.WarnContext(r.Context(), "login gagal", "ip", a.clientIP(r))
		writeError(w, r, http.StatusUnauthorized, "INVALID_CREDENTIALS", "Email atau password salah")
		return
	}
	slog.InfoContext(r.Context(), "login berhasil", "user_id", u.ID)
	a.startSession(w, r, http.StatusOK, u)
}

func (a *API) startSession(w http.ResponseWriter, r *http.Request, code int, u users.User) {
	token, err := a.Sessions.Issue(u.ID, u.Role)
	if err != nil {
		fail(w, r, err)
		return
	}
	auth.SetCookie(w, token)
	writeJSON(w, code, toUserJSON(u))
}

func (a *API) logout(w http.ResponseWriter, r *http.Request) {
	if sess := sessionFrom(r.Context()); sess.ID != "" {
		if err := a.Sessions.Revoke(r.Context(), sess); err != nil {
			fail(w, r, err)
			return
		}
	}
	auth.ClearCookie(w)
	w.WriteHeader(http.StatusNoContent)
}

// Belum masuk adalah keadaan biasa, jadi me menjawab null, bukan error.
func (a *API) me(w http.ResponseWriter, r *http.Request) {
	sess := sessionFrom(r.Context())
	if sess.ID == "" {
		writeJSON(w, http.StatusOK, nil)
		return
	}
	u, err := a.Users.ByID(r.Context(), sess.UserID)
	if errors.Is(err, users.ErrNotFound) {
		auth.ClearCookie(w)
		writeJSON(w, http.StatusOK, nil)
		return
	}
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toUserJSON(u))
}
