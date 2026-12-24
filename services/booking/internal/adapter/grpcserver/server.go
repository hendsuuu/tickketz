package grpcserver

import (
	"context"

	"github.com/google/uuid"
	"google.golang.org/protobuf/types/known/timestamppb"

	bookingv1 "tickketz/gen/booking/v1"
	"tickketz/services/booking/internal/app"
	"tickketz/services/booking/internal/domain"
)

type Server struct {
	bookingv1.UnimplementedBookingServiceServer
	svc *app.Service
}

func New(svc *app.Service) *Server { return &Server{svc: svc} }

func parse(raw string, notFound error) (uuid.UUID, error) {
	id, err := uuid.Parse(raw)
	if err != nil {
		return uuid.Nil, notFound
	}
	return id, nil
}

func parsePair(first string, notFound error, userID string) (uuid.UUID, uuid.UUID, error) {
	id, err := parse(first, notFound)
	if err != nil {
		return uuid.Nil, uuid.Nil, err
	}
	user, err := parse(userID, notFound)
	return id, user, err
}

func (s *Server) JoinQueue(ctx context.Context, req *bookingv1.JoinQueueRequest) (*bookingv1.JoinQueueResponse, error) {
	eventID, userID, err := parsePair(req.GetEventId(), domain.ErrEventNotFound, req.GetUserId())
	if err != nil {
		return nil, err
	}
	turn, err := s.svc.JoinQueue(ctx, eventID, userID)
	if err != nil {
		return nil, err
	}
	res := &bookingv1.JoinQueueResponse{
		Position:       turn.Position,
		SeatsAvailable: int32(turn.SeatsAvailable), // #nosec G115 -- maksimal 2000
	}
	if !turn.AdmittedUntil.IsZero() {
		res.Admitted = true
		res.AdmittedUntil = timestamppb.New(turn.AdmittedUntil)
	}
	return res, nil
}

func (s *Server) LeaveQueue(ctx context.Context, req *bookingv1.LeaveQueueRequest) (*bookingv1.LeaveQueueResponse, error) {
	eventID, userID, err := parsePair(req.GetEventId(), domain.ErrEventNotFound, req.GetUserId())
	if err != nil {
		return nil, err
	}
	if err := s.svc.LeaveQueue(ctx, eventID, userID); err != nil {
		return nil, err
	}
	return &bookingv1.LeaveQueueResponse{}, nil
}

var seatStatus = map[string]bookingv1.SeatStatus{
	"available": bookingv1.SeatStatus_SEAT_STATUS_AVAILABLE,
	"held":      bookingv1.SeatStatus_SEAT_STATUS_HELD,
	"sold":      bookingv1.SeatStatus_SEAT_STATUS_SOLD,
}

func (s *Server) ListSeatStates(ctx context.Context, req *bookingv1.ListSeatStatesRequest) (*bookingv1.ListSeatStatesResponse, error) {
	eventID, err := parse(req.GetEventId(), domain.ErrEventNotFound)
	if err != nil {
		return nil, err
	}
	states, err := s.svc.SeatStates(ctx, eventID)
	if err != nil {
		return nil, err
	}
	res := &bookingv1.ListSeatStatesResponse{Seats: make([]*bookingv1.SeatState, 0, len(states))}
	for _, st := range states {
		res.Seats = append(res.Seats, &bookingv1.SeatState{SeatId: st.SeatID.String(), Status: seatStatus[st.Status], Version: st.Version})
	}
	return res, nil
}

func (s *Server) CreateBooking(ctx context.Context, req *bookingv1.CreateBookingRequest) (*bookingv1.CreateBookingResponse, error) {
	eventID, userID, err := parsePair(req.GetEventId(), domain.ErrEventNotFound, req.GetUserId())
	if err != nil {
		return nil, err
	}
	cmd := app.CreateCommand{
		UserID: userID, EventID: eventID,
		ContactEmail: req.GetContactEmail(), IdempotencyKey: req.GetIdempotencyKey(),
	}
	for _, raw := range req.GetSeatIds() {
		id, err := parse(raw, domain.ErrInvalidSelection)
		if err != nil {
			return nil, err
		}
		cmd.SeatIDs = append(cmd.SeatIDs, id)
	}
	b, err := s.svc.CreateBooking(ctx, cmd)
	if err != nil {
		return nil, err
	}
	return &bookingv1.CreateBookingResponse{Booking: toProto(b)}, nil
}

func (s *Server) GetBooking(ctx context.Context, req *bookingv1.GetBookingRequest) (*bookingv1.GetBookingResponse, error) {
	id, userID, err := parsePair(req.GetBookingId(), domain.ErrBookingNotFound, req.GetUserId())
	if err != nil {
		return nil, err
	}
	b, err := s.svc.Get(ctx, id, userID)
	if err != nil {
		return nil, err
	}
	return &bookingv1.GetBookingResponse{Booking: toProto(b)}, nil
}

func (s *Server) ListBookings(ctx context.Context, req *bookingv1.ListBookingsRequest) (*bookingv1.ListBookingsResponse, error) {
	userID, err := parse(req.GetUserId(), domain.ErrBookingNotFound)
	if err != nil {
		return nil, err
	}
	list, err := s.svc.List(ctx, userID)
	if err != nil {
		return nil, err
	}
	res := &bookingv1.ListBookingsResponse{}
	for _, b := range list {
		res.Bookings = append(res.Bookings, toProto(b))
	}
	return res, nil
}

func (s *Server) CancelBooking(ctx context.Context, req *bookingv1.CancelBookingRequest) (*bookingv1.CancelBookingResponse, error) {
	id, userID, err := parsePair(req.GetBookingId(), domain.ErrBookingNotFound, req.GetUserId())
	if err != nil {
		return nil, err
	}
	if err := s.svc.Cancel(ctx, id, userID); err != nil {
		return nil, err
	}
	return &bookingv1.CancelBookingResponse{}, nil
}

func (s *Server) ListTickets(ctx context.Context, req *bookingv1.ListTicketsRequest) (*bookingv1.ListTicketsResponse, error) {
	id, userID, err := parsePair(req.GetBookingId(), domain.ErrBookingNotFound, req.GetUserId())
	if err != nil {
		return nil, err
	}
	tickets, err := s.svc.Tickets(ctx, id, userID)
	if err != nil {
		return nil, err
	}
	res := &bookingv1.ListTicketsResponse{}
	for _, t := range tickets {
		res.Tickets = append(res.Tickets, ticketToProto(t))
	}
	return res, nil
}

func (s *Server) GetTicket(ctx context.Context, req *bookingv1.GetTicketRequest) (*bookingv1.GetTicketResponse, error) {
	t, err := s.svc.Ticket(ctx, req.GetCode())
	if err != nil {
		return nil, err
	}
	return &bookingv1.GetTicketResponse{Ticket: ticketToProto(t)}, nil
}

func (s *Server) GetSalesStats(ctx context.Context, req *bookingv1.GetSalesStatsRequest) (*bookingv1.GetSalesStatsResponse, error) {
	id, err := parse(req.GetEventId(), domain.ErrEventNotFound)
	if err != nil {
		return nil, err
	}
	st, err := s.svc.Stats(ctx, id)
	if err != nil {
		return nil, err
	}
	// #nosec G115 -- jumlah kursi maksimal 2000 per konser
	return &bookingv1.GetSalesStatsResponse{
		Available: int32(st.Available), Held: int32(st.Held), Sold: int32(st.Sold), DoubleBooked: int32(st.DoubleBooked),
		RevenueIdr: st.RevenueIDR, QueueWaiting: st.Waiting, QueueActive: st.Active,
	}, nil
}

var bookingStatus = map[domain.Status]bookingv1.BookingStatus{
	domain.StatusPendingPayment: bookingv1.BookingStatus_BOOKING_STATUS_PENDING_PAYMENT,
	domain.StatusPaid:           bookingv1.BookingStatus_BOOKING_STATUS_PAID,
	domain.StatusExpired:        bookingv1.BookingStatus_BOOKING_STATUS_EXPIRED,
	domain.StatusCancelled:      bookingv1.BookingStatus_BOOKING_STATUS_CANCELLED,
}

func toProto(b domain.Booking) *bookingv1.Booking {
	out := &bookingv1.Booking{
		Id: b.ID.String(), UserId: b.UserID.String(), EventId: b.EventID.String(), EventTitle: b.EventTitle,
		Status: bookingStatus[b.Status], TotalIdr: b.TotalIDR,
		ExpiresAt: timestamppb.New(b.ExpiresAt), CreatedAt: timestamppb.New(b.CreatedAt),
	}
	for _, seat := range b.Seats {
		out.Seats = append(out.Seats, &bookingv1.BookedSeat{SeatId: seat.ID.String(), Label: seat.Label, PriceIdr: seat.PriceIDR})
	}
	return out
}

func ticketToProto(t domain.Ticket) *bookingv1.Ticket {
	return &bookingv1.Ticket{
		Code: t.Code, EventId: t.EventID.String(), EventTitle: t.EventTitle, Venue: t.Venue,
		StartsAt: timestamppb.New(t.StartsAt), SeatLabel: t.SeatLabel,
	}
}
