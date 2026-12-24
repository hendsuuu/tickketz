package run

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

const token = "token-internal-untuk-test-simulator"

// fakeGateway meniru rute yang dipakai pembeli virtual. Bila oversell, kursi yang
// sudah laku tetap ditawarkan dan dijual lagi.
type fakeGateway struct {
	oversell bool

	mu       sync.Mutex
	calls    int
	seats    map[string]string // kursi ke status
	bookings map[string]*booking
	setups   int
}

func newFakeGateway(t *testing.T, seats int, oversell bool) (*fakeGateway, string) {
	t.Helper()
	f := &fakeGateway{oversell: oversell, seats: map[string]string{}, bookings: map[string]*booking{}}
	for i := range seats {
		f.seats[fmt.Sprintf("kursi-%d", i)] = "available"
	}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /internal/simulations/setup", f.setup)
	mux.HandleFunc("POST /v1/events/e1/queue", func(w http.ResponseWriter, _ *http.Request) { reply(w, 200, map[string]bool{"admitted": true}) })
	mux.HandleFunc("DELETE /v1/events/e1/queue", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(204) })
	mux.HandleFunc("GET /v1/events/e1/seats", f.listSeats)
	mux.HandleFunc("POST /v1/bookings", f.hold)
	mux.HandleFunc("GET /v1/bookings/{id}/payment", func(w http.ResponseWriter, _ *http.Request) { reply(w, 200, map[string]string{}) })
	mux.HandleFunc("POST /v1/mock-payments/{id}", f.pay)
	mux.HandleFunc("GET /v1/bookings/{id}", f.get)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.calls++
		hiccup := f.calls%10 == 0 && !strings.HasPrefix(r.URL.Path, "/internal")
		f.mu.Unlock()
		if hiccup { // server sesekali terganggu, pembeli harus mencoba lagi
			reply(w, http.StatusBadGateway, nil)
			return
		}
		mux.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	return f, srv.URL
}

func (f *fakeGateway) setup(w http.ResponseWriter, r *http.Request) {
	var in struct{ Buyers int }
	if r.Header.Get("X-Internal-Token") != token || json.NewDecoder(r.Body).Decode(&in) != nil {
		reply(w, 401, nil)
		return
	}
	f.mu.Lock()
	f.setups++
	f.mu.Unlock()
	sessions := make([]string, in.Buyers)
	for i := range sessions {
		sessions[i] = fmt.Sprintf("sesi-%d", i)
	}
	reply(w, 200, map[string]any{"event_id": "e1", "cookie": "sesi", "sessions": sessions})
}

func (f *fakeGateway) listSeats(w http.ResponseWriter, _ *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := []map[string]string{}
	for id, status := range f.seats {
		if f.oversell {
			status = "available"
		}
		out = append(out, map[string]string{"id": id, "status": status})
	}
	reply(w, 200, out)
}

func (f *fakeGateway) hold(w http.ResponseWriter, r *http.Request) {
	var in struct {
		SeatIDs []string `json:"seat_ids"`
	}
	_ = json.NewDecoder(r.Body).Decode(&in)
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, id := range in.SeatIDs {
		if f.seats[id] != "available" && !f.oversell {
			reply(w, 409, map[string]any{"error": map[string]string{"code": "SEAT_TAKEN"}})
			return
		}
	}
	b := &booking{ID: fmt.Sprintf("b%d", len(f.bookings)), Status: "pending_payment"}
	for _, id := range in.SeatIDs {
		f.seats[id] = "held"
		b.Seats = append(b.Seats, struct {
			SeatID string `json:"seat_id"`
		}{id})
	}
	f.bookings[b.ID] = b
	reply(w, 201, b)
}

func (f *fakeGateway) pay(w http.ResponseWriter, r *http.Request) {
	var in struct{ Success bool }
	_ = json.NewDecoder(r.Body).Decode(&in)
	f.mu.Lock()
	defer f.mu.Unlock()
	b := f.bookings[r.PathValue("id")]
	b.Status = "cancelled"
	if in.Success {
		b.Status = "paid"
	}
	w.WriteHeader(204)
}

func (f *fakeGateway) get(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	reply(w, 200, f.bookings[r.PathValue("id")])
}

func finished(t *testing.T, m *Manager) Snapshot {
	t.Helper()
	for deadline := time.Now().Add(40 * time.Second); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		if s, _ := m.Current(); s.FinishedAt != nil {
			return s
		}
	}
	t.Fatal("simulasi tidak selesai")
	return Snapshot{}
}

func TestSimulasi(t *testing.T) {
	t.Parallel()
	const buyers, seats = 80, 20
	f, url := newFakeGateway(t, seats, false)
	m := NewManager(t.Context(), url, url, token)
	if _, ok := m.Current(); ok {
		t.Fatal("ada hasil sebelum simulasi pertama")
	}
	if _, ok := m.Start(buyers); !ok {
		t.Fatal("simulasi pertama ditolak")
	}
	if _, ok := m.Start(buyers); ok {
		t.Fatal("dua simulasi berjalan sekaligus")
	}
	s := finished(t, m)
	total := 0
	for _, n := range s.Outcomes {
		total += n
	}
	if s.Status != "done" || total != buyers || s.Stages[StageDone] != buyers || s.Outcomes[OutcomeError] != 0 {
		t.Errorf("hasil: %+v", s)
	}
	if s.SeatsSold == 0 || s.SeatsSold > seats || s.DoubleSold != 0 || s.HoldSamples == 0 {
		t.Errorf("kursi: %+v", s)
	}
	m.Wait()
	if f.setups != 1 {
		t.Errorf("persiapan dipanggil %d kali", f.setups)
	}
}

// Angka "terjual ganda" hanya berarti kalau penghitungnya benar-benar bisa menangkap kesalahan.
func TestPenghitungMenangkapPenjualanGanda(t *testing.T) {
	t.Parallel()
	_, url := newFakeGateway(t, 2, true)
	m := NewManager(t.Context(), url, url, token)
	m.Start(40)
	if s := finished(t, m); s.DoubleSold == 0 {
		t.Errorf("penjualan ganda tidak terdeteksi: %+v", s)
	}
}

func TestPersiapanGagal(t *testing.T) {
	t.Parallel()
	_, url := newFakeGateway(t, 2, false)
	m := NewManager(t.Context(), url, url, "token salah")
	m.Start(5)
	if s := finished(t, m); s.Status != "failed" {
		t.Errorf("status %s", s.Status)
	}
}

func TestPercentile(t *testing.T) {
	values := make([]float64, 100)
	for i := range values {
		values[i] = float64(100 - i)
	}
	if got := percentile(values, 0.95); got != 96 {
		t.Errorf("p95 = %v", got)
	}
	if percentile(nil, 0.95) != 0 || percentile([]float64{7}, 0.95) != 7 {
		t.Error("contoh sedikit")
	}
}
