package domain

import (
	"slices"
	"time"

	"github.com/google/uuid"

	"tickketz/pkg/apperr"
)

// Batas mutlak satu request. Batas per konser ada di kolom sales.max_seats.
const maxSelection = 10

var (
	ErrInvalidSelection = apperr.Invalid("INVALID_SELECTION", "Pilihan kursi tidak valid")
	ErrKeyReused        = apperr.Conflict("IDEMPOTENCY_KEY_REUSED", "Kunci idempotensi sudah dipakai untuk pilihan lain")
	ErrEventNotFound    = apperr.NotFound("EVENT_NOT_FOUND", "Konser tidak ditemukan")
	ErrSaleNotOpen      = apperr.Conflict("SALE_NOT_OPEN", "Penjualan belum dibuka")
	ErrSaleClosed       = apperr.Conflict("SALE_CLOSED", "Penjualan sudah ditutup")
	ErrNotAdmitted      = apperr.Forbidden("NOT_ADMITTED", "Belum giliranmu, silakan antre")
	ErrSeatTaken        = apperr.Conflict("SEAT_TAKEN", "Kursi baru saja diambil orang lain")
	ErrSeatLimit        = apperr.Conflict("SEAT_LIMIT_EXCEEDED", "Melebihi batas kursi per orang")
	ErrActiveBooking    = apperr.Conflict("ACTIVE_BOOKING_EXISTS", "Selesaikan booking sebelumnya dulu")
	ErrBookingNotFound  = apperr.NotFound("BOOKING_NOT_FOUND", "Booking tidak ditemukan")
	ErrNotCancellable   = apperr.Conflict("BOOKING_NOT_CANCELLABLE", "Booking ini tidak bisa dibatalkan")
	ErrTicketNotFound   = apperr.NotFound("TICKET_NOT_FOUND", "Tiket tidak ditemukan")
)

type Status string

const (
	StatusPendingPayment Status = "pending_payment"
	StatusPaid           Status = "paid"
	StatusExpired        Status = "expired"
	StatusCancelled      Status = "cancelled"
)

type Seat struct {
	ID       uuid.UUID
	Label    string
	PriceIDR int64
}

type Booking struct {
	ID         uuid.UUID
	UserID     uuid.UUID
	EventID    uuid.UUID
	EventTitle string
	Status     Status
	TotalIDR   int64
	ExpiresAt  time.Time
	CreatedAt  time.Time
	Seats      []Seat
}

func (b Booking) Matches(eventID uuid.UUID, seatIDs []uuid.UUID) bool {
	return b.EventID == eventID && len(b.Seats) == len(seatIDs) &&
		!slices.ContainsFunc(b.Seats, func(s Seat) bool { return !slices.Contains(seatIDs, s.ID) })
}

type Sale struct {
	OpensAt        time.Time
	StartsAt       time.Time
	SeatsAvailable int
}

func (s Sale) CheckOpen(now time.Time) error {
	switch {
	case now.Before(s.OpensAt):
		return ErrSaleNotOpen
	case !now.Before(s.StartsAt):
		return ErrSaleClosed
	}
	return nil
}

type SeatState struct {
	SeatID  uuid.UUID
	Status  string
	Version int64
}

type Ticket struct {
	Code       string
	EventID    uuid.UUID
	EventTitle string
	Venue      string
	StartsAt   time.Time
	SeatLabel  string
}

type Stats struct {
	Available    int
	Held         int
	Sold         int
	DoubleBooked int
	RevenueIDR   int64
	Waiting      int64
	Active       int64
}

func ValidateSelection(seatIDs []uuid.UUID) error {
	if len(seatIDs) == 0 || len(seatIDs) > maxSelection {
		return ErrInvalidSelection
	}
	for i, id := range seatIDs {
		if slices.Contains(seatIDs[:i], id) {
			return ErrInvalidSelection
		}
	}
	return nil
}
