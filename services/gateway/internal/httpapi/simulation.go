package httpapi

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	eventv1 "tickketz/gen/event/v1"
	"tickketz/pkg/grpcx"
	"tickketz/services/gateway/internal/auth"
)

const internalTokenHeader = "X-Internal-Token"

func (a *API) forwardToSimulator(w http.ResponseWriter, r *http.Request, path string, body io.Reader) {
	if a.SimulatorURL == "" {
		writeError(w, r, http.StatusNotFound, "SIMULATION_DISABLED", "Simulasi tidak diaktifkan di server ini")
		return
	}
	req, err := http.NewRequestWithContext(r.Context(), r.Method, a.SimulatorURL+path, body)
	if err != nil {
		fail(w, r, err)
		return
	}
	req.Header.Set(internalTokenHeader, a.InternalToken)
	res, err := http.DefaultClient.Do(req) // #nosec G704 -- alamatnya dari konfigurasi, path-nya konstan
	if err != nil {
		slog.ErrorContext(r.Context(), "menghubungi simulator", "error", err)
		writeError(w, r, http.StatusServiceUnavailable, "UNAVAILABLE", "Simulator belum siap, coba lagi")
		return
	}
	defer res.Body.Close()
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(res.StatusCode)
	_, _ = io.Copy(w, io.LimitReader(res.Body, 256<<10))
}

func (a *API) startSimulation(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Buyers int `json:"buyers"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	if req.Buyers < 10 || req.Buyers > 1000 {
		writeError(w, r, http.StatusBadRequest, "INVALID_BUYERS", "Jumlah pembeli harus 10 sampai 1.000")
		return
	}
	a.forwardToSimulator(w, r, "/simulations", strings.NewReader(fmt.Sprintf(`{"buyers":%d}`, req.Buyers)))
}

func (a *API) currentSimulation(w http.ResponseWriter, r *http.Request) {
	a.forwardToSimulator(w, r, "/simulations/current", nil)
}

// InternalRoutes dilayani di port terpisah yang tidak diteruskan Caddy.
func (a *API) InternalRoutes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /internal/simulations/setup", func(w http.ResponseWriter, r *http.Request) {
		if !grpcx.TokenMatches(r.Header.Get(internalTokenHeader), a.InternalToken) {
			slog.WarnContext(r.Context(), "akses internal ditolak")
			writeError(w, r, http.StatusUnauthorized, "UNAUTHENTICATED", "Token internal tidak valid")
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, maxBody)
		var req struct {
			Buyers int `json:"buyers"`
		}
		if !readJSON(w, r, &req) {
			return
		}
		eventID, sessions, err := a.setupSimulation(r.Context(), req.Buyers)
		if err != nil {
			fail(w, r, err)
			return
		}
		writeJSON(w, http.StatusCreated, map[string]any{"event_id": eventID, "cookie": auth.CookieName, "sessions": sessions})
	})
	return mux
}

func (a *API) setupSimulation(ctx context.Context, buyers int) (string, []string, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	now := time.Now()
	res, err := a.Events.CreateEvent(ctx, &eventv1.CreateEventRequest{
		Title: "Simulasi rebutan tiket", Venue: "Panggung virtual", MaxSeatsPerUser: 4, Simulation: true,
		StartsAt: timestamppb.New(now.Add(24 * time.Hour)), SaleOpensAt: timestamppb.New(now.Add(-time.Minute)),
		Sections: []*eventv1.SectionInput{
			{Name: "Depan", PriceIdr: 750_000, Rows: 2, SeatsPerRow: 10},
			{Name: "Tribun", PriceIdr: 300_000, Rows: 8, SeatsPerRow: 10},
		},
	})
	if err != nil {
		return "", nil, err
	}
	eventID := res.GetEvent().GetId()
	if _, err := a.Events.PublishEvent(ctx, &eventv1.PublishEventRequest{EventId: eventID}); err != nil {
		return "", nil, err
	}
	ids, err := a.Users.CreateSimulated(ctx, buyers)
	if err != nil {
		return "", nil, err
	}
	sessions := make([]string, 0, len(ids))
	for _, id := range ids {
		token, err := a.Sessions.Issue(id, auth.RoleSimulated)
		if err != nil {
			return "", nil, err
		}
		sessions = append(sessions, token)
	}
	return eventID, sessions, nil
}
