package grpcserver

import (
	"context"

	"github.com/google/uuid"
	"google.golang.org/protobuf/types/known/timestamppb"

	eventv1 "tickketz/gen/event/v1"
	"tickketz/services/event/internal/app"
	"tickketz/services/event/internal/domain"
)

type Server struct {
	eventv1.UnimplementedEventServiceServer
	svc *app.Service
}

func New(svc *app.Service) *Server { return &Server{svc: svc} }

func (s *Server) CreateEvent(ctx context.Context, req *eventv1.CreateEventRequest) (*eventv1.CreateEventResponse, error) {
	d := domain.Draft{
		Title: req.GetTitle(), Venue: req.GetVenue(),
		StartsAt: req.GetStartsAt().AsTime(), SaleOpensAt: req.GetSaleOpensAt().AsTime(),
		MaxSeatsPerUser: int(req.GetMaxSeatsPerUser()), Simulation: req.GetSimulation(),
	}
	for _, sec := range req.GetSections() {
		d.Sections = append(d.Sections, domain.SectionDraft{
			Name: sec.GetName(), PriceIDR: sec.GetPriceIdr(), Rows: int(sec.GetRows()), SeatsPerRow: int(sec.GetSeatsPerRow()),
		})
	}
	event, err := s.svc.CreateDraft(ctx, d)
	if err != nil {
		return nil, err
	}
	return &eventv1.CreateEventResponse{Event: toProto(event)}, nil
}

func (s *Server) PublishEvent(ctx context.Context, req *eventv1.PublishEventRequest) (*eventv1.PublishEventResponse, error) {
	id, err := parseID(req.GetEventId())
	if err != nil {
		return nil, err
	}
	if err := s.svc.Publish(ctx, id); err != nil {
		return nil, err
	}
	return &eventv1.PublishEventResponse{}, nil
}

func (s *Server) ListEvents(ctx context.Context, req *eventv1.ListEventsRequest) (*eventv1.ListEventsResponse, error) {
	list, err := s.svc.List(ctx, req.GetIncludeDrafts())
	if err != nil {
		return nil, err
	}
	res := &eventv1.ListEventsResponse{}
	for _, e := range list {
		res.Events = append(res.Events, toProto(e))
	}
	return res, nil
}

func (s *Server) GetEvent(ctx context.Context, req *eventv1.GetEventRequest) (*eventv1.GetEventResponse, error) {
	id, err := parseID(req.GetEventId())
	if err != nil {
		return nil, err
	}
	event, err := s.svc.Get(ctx, id, req.GetIncludeDrafts())
	if err != nil {
		return nil, err
	}
	return &eventv1.GetEventResponse{Event: toProto(event)}, nil
}

func (s *Server) ListSeats(ctx context.Context, req *eventv1.ListSeatsRequest) (*eventv1.ListSeatsResponse, error) {
	id, err := parseID(req.GetEventId())
	if err != nil {
		return nil, err
	}
	seats, err := s.svc.ListSeats(ctx, id)
	if err != nil {
		return nil, err
	}
	res := &eventv1.ListSeatsResponse{Seats: make([]*eventv1.Seat, 0, len(seats))}
	for _, seat := range seats {
		res.Seats = append(res.Seats, &eventv1.Seat{
			Id: seat.ID.String(), SectionId: seat.SectionID.String(), Label: seat.Label,
			Row: int32(seat.Row), Col: int32(seat.Col), PriceIdr: seat.PriceIDR, // #nosec G115 -- dibatasi domain.Build
		})
	}
	return res, nil
}

func parseID(raw string) (uuid.UUID, error) {
	id, err := uuid.Parse(raw)
	if err != nil {
		return uuid.Nil, domain.ErrNotFound
	}
	return id, nil
}

func toProto(e domain.Event) *eventv1.Event {
	out := &eventv1.Event{
		Id: e.ID.String(), Title: e.Title, Venue: e.Venue,
		StartsAt: timestamppb.New(e.StartsAt), SaleOpensAt: timestamppb.New(e.SaleOpensAt),
		Status: eventv1.EventStatus_EVENT_STATUS_DRAFT, Simulation: e.Simulation,
		MaxSeatsPerUser: int32(e.MaxSeatsPerUser), // #nosec G115 -- 1 sampai 10
	}
	if e.Status == domain.StatusPublished {
		out.Status = eventv1.EventStatus_EVENT_STATUS_PUBLISHED
	}
	for _, sec := range e.Sections {
		out.Sections = append(out.Sections, &eventv1.Section{
			Id: sec.ID.String(), Name: sec.Name, PriceIdr: sec.PriceIDR, SeatCount: int32(sec.SeatCount), // #nosec G115 -- maksimal 2000
		})
	}
	return out
}
