package httpapi

import (
	"context"
	"net/http"
	"sync"
	"time"

	"golang.org/x/sync/errgroup"
	"google.golang.org/protobuf/types/known/timestamppb"

	bookingv1 "tickketz/gen/booking/v1"
	eventv1 "tickketz/gen/event/v1"
)

type sectionJSON struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	PriceIDR  int64  `json:"price_idr"`
	SeatCount int32  `json:"seat_count"`
}

type eventJSON struct {
	ID              string        `json:"id"`
	Title           string        `json:"title"`
	Venue           string        `json:"venue"`
	StartsAt        time.Time     `json:"starts_at"`
	SaleOpensAt     time.Time     `json:"sale_opens_at"`
	Status          string        `json:"status"`
	MaxSeatsPerUser int32         `json:"max_seats_per_user"`
	Sections        []sectionJSON `json:"sections"`
}

func toEventJSON(e *eventv1.Event) eventJSON {
	out := eventJSON{
		ID: e.GetId(), Title: e.GetTitle(), Venue: e.GetVenue(),
		StartsAt: e.GetStartsAt().AsTime(), SaleOpensAt: e.GetSaleOpensAt().AsTime(),
		Status: "draft", MaxSeatsPerUser: e.GetMaxSeatsPerUser(),
		Sections: make([]sectionJSON, 0, len(e.GetSections())),
	}
	if e.GetStatus() == eventv1.EventStatus_EVENT_STATUS_PUBLISHED {
		out.Status = "published"
	}
	for _, s := range e.GetSections() {
		out.Sections = append(out.Sections, sectionJSON{ID: s.GetId(), Name: s.GetName(), PriceIDR: s.GetPriceIdr(), SeatCount: s.GetSeatCount()})
	}
	return out
}

func (a *API) writeEvents(w http.ResponseWriter, r *http.Request, includeDrafts bool) {
	res, err := a.Events.ListEvents(r.Context(), &eventv1.ListEventsRequest{IncludeDrafts: includeDrafts})
	if err != nil {
		fail(w, r, err)
		return
	}
	out := make([]eventJSON, 0, len(res.GetEvents()))
	for _, e := range res.GetEvents() {
		out = append(out, toEventJSON(e))
	}
	writeJSON(w, http.StatusOK, out)
}

func (a *API) listEvents(w http.ResponseWriter, r *http.Request)      { a.writeEvents(w, r, false) }
func (a *API) adminListEvents(w http.ResponseWriter, r *http.Request) { a.writeEvents(w, r, true) }

func (a *API) getEvent(w http.ResponseWriter, r *http.Request) {
	res, err := a.Events.GetEvent(r.Context(), &eventv1.GetEventRequest{EventId: r.PathValue("id")})
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toEventJSON(res.GetEvent()))
}

type seatJSON struct {
	ID        string `json:"id"`
	SectionID string `json:"section_id"`
	Label     string `json:"label"`
	Row       int32  `json:"row"`
	Col       int32  `json:"col"`
	PriceIDR  int64  `json:"price_idr"`
	Status    string `json:"status"`
	Version   int64  `json:"version"`
}

var seatStatusName = map[bookingv1.SeatStatus]string{
	bookingv1.SeatStatus_SEAT_STATUS_AVAILABLE: "available",
	bookingv1.SeatStatus_SEAT_STATUS_HELD:      "held",
	bookingv1.SeatStatus_SEAT_STATUS_SOLD:      "sold",
}

func (a *API) listSeats(w http.ResponseWriter, r *http.Request) {
	eventID := r.PathValue("id")

	var layout []*eventv1.Seat
	var states []*bookingv1.SeatState
	g, gctx := errgroup.WithContext(r.Context())
	g.Go(func() (err error) {
		layout, err = a.layouts.get(gctx, eventID, a.Events)
		return err
	})
	g.Go(func() error {
		res, err := a.Bookings.ListSeatStates(gctx, &bookingv1.ListSeatStatesRequest{EventId: eventID})
		states = res.GetSeats()
		return err
	})
	if err := g.Wait(); err != nil {
		fail(w, r, err)
		return
	}

	byID := make(map[string]*bookingv1.SeatState, len(states))
	for _, s := range states {
		byID[s.GetSeatId()] = s
	}
	out := make([]seatJSON, 0, len(layout))
	for _, s := range layout {
		seat := seatJSON{
			ID: s.GetId(), SectionID: s.GetSectionId(), Label: s.GetLabel(),
			Row: s.GetRow(), Col: s.GetCol(), PriceIDR: s.GetPriceIdr(), Status: "available",
		}
		if st, ok := byID[s.GetId()]; ok {
			seat.Status, seat.Version = seatStatusName[st.GetStatus()], st.GetVersion()
		}
		out = append(out, seat)
	}
	writeJSON(w, http.StatusOK, out)
}

// Denah konser yang sudah terbit tidak pernah berubah lagi.
type layoutCache struct {
	mu    sync.Mutex
	items map[string][]*eventv1.Seat
}

const maxLayouts = 100

func newLayoutCache() *layoutCache { return &layoutCache{items: map[string][]*eventv1.Seat{}} }

func (c *layoutCache) get(ctx context.Context, eventID string, events eventv1.EventServiceClient) ([]*eventv1.Seat, error) {
	c.mu.Lock()
	seats, ok := c.items[eventID]
	c.mu.Unlock()
	if ok {
		return seats, nil
	}
	res, err := events.ListSeats(ctx, &eventv1.ListSeatsRequest{EventId: eventID})
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.items) >= maxLayouts {
		for id := range c.items { // membuang satu yang mana saja sudah cukup
			delete(c.items, id)
			break
		}
	}
	c.items[eventID] = res.GetSeats()
	return res.GetSeats(), nil
}

type createEventRequest struct {
	Title           string    `json:"title"`
	Venue           string    `json:"venue"`
	StartsAt        time.Time `json:"starts_at"`
	SaleOpensAt     time.Time `json:"sale_opens_at"`
	MaxSeatsPerUser int32     `json:"max_seats_per_user"`
	Sections        []struct {
		Name        string `json:"name"`
		PriceIDR    int64  `json:"price_idr"`
		Rows        int32  `json:"rows"`
		SeatsPerRow int32  `json:"seats_per_row"`
	} `json:"sections"`
}

func (a *API) adminCreateEvent(w http.ResponseWriter, r *http.Request) {
	var req createEventRequest
	if !readJSON(w, r, &req) {
		return
	}
	in := &eventv1.CreateEventRequest{
		Title: req.Title, Venue: req.Venue, MaxSeatsPerUser: req.MaxSeatsPerUser,
		StartsAt: timestamppb.New(req.StartsAt), SaleOpensAt: timestamppb.New(req.SaleOpensAt),
	}
	for _, s := range req.Sections {
		in.Sections = append(in.Sections, &eventv1.SectionInput{Name: s.Name, PriceIdr: s.PriceIDR, Rows: s.Rows, SeatsPerRow: s.SeatsPerRow})
	}
	res, err := a.Events.CreateEvent(r.Context(), in)
	if err != nil {
		fail(w, r, err)
		return
	}
	audit(r, "konser dibuat", res.GetEvent().GetId())
	writeJSON(w, http.StatusCreated, toEventJSON(res.GetEvent()))
}

func (a *API) adminPublishEvent(w http.ResponseWriter, r *http.Request) {
	if _, err := a.Events.PublishEvent(r.Context(), &eventv1.PublishEventRequest{EventId: r.PathValue("id")}); err != nil {
		fail(w, r, err)
		return
	}
	audit(r, "konser dipublikasikan", r.PathValue("id"))
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) adminStats(w http.ResponseWriter, r *http.Request) {
	res, err := a.Bookings.GetSalesStats(r.Context(), &bookingv1.GetSalesStatsRequest{EventId: r.PathValue("id")})
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]int64{
		"available": int64(res.GetAvailable()), "held": int64(res.GetHeld()), "sold": int64(res.GetSold()),
		"double_booked": int64(res.GetDoubleBooked()), "revenue_idr": res.GetRevenueIdr(),
		"queue_waiting": res.GetQueueWaiting(), "queue_active": res.GetQueueActive(),
	})
}
