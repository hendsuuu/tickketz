package run

import (
	"encoding/json"
	"net/http"

	"tickketz/pkg/grpcx"
)

func reply(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func replyError(w http.ResponseWriter, code int, reason, message string) {
	reply(w, code, map[string]any{"error": map[string]string{"code": reason, "message": message}})
}

func (m *Manager) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /simulations", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Buyers int `json:"buyers"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&req); err != nil {
			replyError(w, http.StatusBadRequest, "INVALID_BODY", "Isi request tidak valid")
			return
		}
		snap, ok := m.Start(req.Buyers)
		if !ok {
			replyError(w, http.StatusConflict, "SIMULATION_RUNNING", "Simulasi lain masih berjalan, tunggu sampai selesai")
			return
		}
		reply(w, http.StatusAccepted, snap)
	})
	mux.HandleFunc("GET /simulations/current", func(w http.ResponseWriter, _ *http.Request) {
		snap, ok := m.Current()
		if !ok {
			replyError(w, http.StatusNotFound, "SIMULATION_NOT_FOUND", "Belum ada simulasi")
			return
		}
		reply(w, http.StatusOK, snap)
	})

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !grpcx.TokenMatches(r.Header.Get("X-Internal-Token"), m.token) {
			replyError(w, http.StatusUnauthorized, "UNAUTHENTICATED", "Token internal tidak valid")
			return
		}
		mux.ServeHTTP(w, r)
	})
}
