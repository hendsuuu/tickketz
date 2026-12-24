package run

import (
	"context"
	"errors"
	"log/slog"
	"maps"
	"net/http"
	"slices"
	"sync"
	"time"
)

const maxDuration = 90 * time.Second

type Snapshot struct {
	EventID     string          `json:"event_id,omitempty"`
	Buyers      int             `json:"buyers"`
	Status      string          `json:"status"` // preparing, running, done, failed
	StartedAt   time.Time       `json:"started_at"`
	FinishedAt  *time.Time      `json:"finished_at,omitempty"`
	Stages      map[Stage]int   `json:"stages"`
	Outcomes    map[Outcome]int `json:"outcomes"`
	LostRaces   int             `json:"lost_races"`
	SeatsSold   int             `json:"seats_sold"`
	DoubleSold  int             `json:"double_sold"`
	HoldP95MS   float64         `json:"hold_p95_ms"`
	HoldSamples int             `json:"hold_samples"`
}

type Run struct {
	mu         sync.Mutex
	state      Snapshot
	holdMS     []float64
	seatOwners map[string]int
}

func newRun(buyers int) *Run {
	return &Run{
		state: Snapshot{
			Buyers: buyers, Status: "preparing", StartedAt: time.Now(),
			Stages: map[Stage]int{}, Outcomes: map[Outcome]int{},
		},
		seatOwners: map[string]int{},
	}
}

func (r *Run) update(change func(*Snapshot)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	change(&r.state)
}

func (r *Run) finish(status string) {
	now := time.Now()
	r.update(func(s *Snapshot) { s.Status, s.FinishedAt = status, &now })
}

func (r *Run) recordHold(d time.Duration, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err == nil || errors.Is(err, ErrSeatTaken) {
		r.holdMS = append(r.holdMS, float64(d.Microseconds())/1000)
	}
	if errors.Is(err, ErrSeatTaken) {
		r.state.LostRaces++
	}
}

func (r *Run) recordSold(b booking) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, s := range b.Seats {
		r.seatOwners[s.SeatID]++
	}
}

func (r *Run) Snapshot() Snapshot {
	r.mu.Lock()
	defer r.mu.Unlock()
	s := r.state
	s.Stages, s.Outcomes = maps.Clone(s.Stages), maps.Clone(s.Outcomes)
	s.SeatsSold, s.HoldSamples, s.HoldP95MS = len(r.seatOwners), len(r.holdMS), percentile(r.holdMS, 0.95)
	for _, owners := range r.seatOwners {
		if owners > 1 {
			s.DoubleSold++
		}
	}
	return s
}

func percentile(values []float64, p float64) float64 {
	if len(values) == 0 {
		return 0
	}
	sorted := slices.Sorted(slices.Values(values))
	return sorted[min(int(float64(len(sorted))*p), len(sorted)-1)]
}

type Manager struct {
	http        *http.Client
	gatewayURL  string
	internalURL string
	token       string
	ctx         context.Context
	wg          sync.WaitGroup

	mu   sync.Mutex
	last *Run
}

func NewManager(ctx context.Context, gatewayURL, internalURL, token string) *Manager {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.MaxIdleConns, transport.MaxIdleConnsPerHost, transport.MaxConnsPerHost = 256, 256, 256
	return &Manager{
		http:       &http.Client{Transport: transport, Timeout: 30 * time.Second},
		gatewayURL: gatewayURL, internalURL: internalURL, token: token, ctx: ctx,
	}
}

func (m *Manager) Start(buyers int) (Snapshot, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.last != nil && m.last.Snapshot().FinishedAt == nil {
		return Snapshot{}, false
	}
	r := newRun(buyers)
	m.last = r
	m.wg.Go(func() { m.execute(r) })
	return r.Snapshot(), true
}

func (m *Manager) Current() (Snapshot, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.last == nil {
		return Snapshot{}, false
	}
	return m.last.Snapshot(), true
}

func (m *Manager) Wait() { m.wg.Wait() }

func (m *Manager) execute(r *Run) {
	ctx, cancel := context.WithTimeout(m.ctx, maxDuration)
	defer cancel()

	var setup struct {
		EventID  string   `json:"event_id"`
		Cookie   string   `json:"cookie"`
		Sessions []string `json:"sessions"`
	}
	internal := &Client{http: m.http, base: m.internalURL}
	_, err := internal.do(ctx, http.MethodPost, "/internal/simulations/setup", map[string]int{"buyers": r.state.Buyers}, &setup,
		map[string]string{"X-Internal-Token": m.token})
	if err == nil && len(setup.Sessions) == 0 {
		err = errors.New("gateway tidak memberi satu pun sesi")
	}
	if err == nil {
		err = m.waitForSale(ctx, setup.EventID, setup.Cookie+"="+setup.Sessions[0])
	}
	if err != nil {
		slog.ErrorContext(ctx, "menyiapkan simulasi", "error", err)
		r.finish("failed")
		return
	}

	r.update(func(s *Snapshot) { s.EventID, s.Status = setup.EventID, "running" })
	slog.InfoContext(ctx, "simulasi dimulai", "event_id", setup.EventID, "pembeli", len(setup.Sessions))

	var buyers sync.WaitGroup
	for _, token := range setup.Sessions {
		c := &Client{http: m.http, base: m.gatewayURL, cookie: setup.Cookie + "=" + token}
		buyers.Go(func() {
			outcome := r.buyer(ctx, c, setup.EventID)
			r.update(func(s *Snapshot) { s.Outcomes[outcome]++ })
		})
	}
	buyers.Wait()
	r.finish("done")
	slog.InfoContext(ctx, "simulasi selesai", "hasil", r.Snapshot())
}

// waitForSale menunggu kabar konser sampai di service booking lewat NATS.
func (m *Manager) waitForSale(ctx context.Context, eventID, cookie string) error {
	c := &Client{http: m.http, base: m.gatewayURL, cookie: cookie}
	for {
		_, err := c.JoinQueue(ctx, eventID)
		if apiErr, ok := errors.AsType[*apiError](err); !ok || apiErr.code != "EVENT_NOT_FOUND" {
			return err
		}
		if err := sleep(ctx, 200*time.Millisecond); err != nil {
			return err
		}
	}
}
