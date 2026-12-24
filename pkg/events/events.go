// Package events berisi bentuk pesan yang dikirim lewat NATS.
// Kolom baru boleh ditambah; kolom lama tidak dihapus atau diubah artinya.
package events

import (
	"time"

	"github.com/google/uuid"
)

const (
	SubjectEventPublished        = "event.published"
	SubjectBookingCreated        = "booking.created"
	SubjectBookingPaid           = "booking.paid"
	SubjectBookingExpired        = "booking.expired"
	SubjectBookingCancelled      = "booking.cancelled"
	SubjectBookingRefundRequired = "booking.refund_required"
	SubjectPaymentSucceeded      = "payment.succeeded"
	SubjectPaymentFailed         = "payment.failed"

	SeatChangedPrefix = "seat.changed."
)

func SeatChangedSubject(eventID uuid.UUID) string { return SeatChangedPrefix + eventID.String() }

type PublishedSeat struct {
	SeatID   uuid.UUID `json:"seat_id"`
	Label    string    `json:"label"`
	PriceIDR int64     `json:"price_idr"`
}

type EventPublished struct {
	EventID     uuid.UUID       `json:"event_id"`
	Title       string          `json:"title"`
	Venue       string          `json:"venue"`
	StartsAt    time.Time       `json:"starts_at"`
	SaleOpensAt time.Time       `json:"sale_opens_at"`
	MaxSeats    int             `json:"max_seats"`
	Seats       []PublishedSeat `json:"seats"`
}

// Booking dipakai oleh booking.created, booking.expired, dan booking.cancelled.
// Urutan field mengikuti kolom RETURNING di service booking.
type Booking struct {
	BookingID uuid.UUID `json:"booking_id"`
	UserID    uuid.UUID `json:"user_id"`
	EventID   uuid.UUID `json:"event_id"`
	TotalIDR  int64     `json:"total_idr"`
	ExpiresAt time.Time `json:"expires_at"`
}

type Ticket struct {
	Code      string `json:"code"`
	SeatLabel string `json:"seat_label"`
}

type BookingPaid struct {
	BookingID    uuid.UUID `json:"booking_id"`
	EventID      uuid.UUID `json:"event_id"`
	EventTitle   string    `json:"event_title"`
	Venue        string    `json:"venue"`
	StartsAt     time.Time `json:"starts_at"`
	ContactEmail string    `json:"contact_email"`
	Tickets      []Ticket  `json:"tickets"`
}

type RefundRequired struct {
	BookingID    uuid.UUID `json:"booking_id"`
	EventTitle   string    `json:"event_title"`
	ContactEmail string    `json:"contact_email"`
}

// Payment dipakai oleh payment.succeeded dan payment.failed.
type Payment struct {
	PaymentID uuid.UUID `json:"payment_id"`
	BookingID uuid.UUID `json:"booking_id"`
	AmountIDR int64     `json:"amount_idr"`
}

type SeatChange struct {
	SeatID  uuid.UUID `json:"seat_id"`
	Status  string    `json:"status"`
	Version int64     `json:"version"`
}

type SeatChanged struct {
	Seats []SeatChange `json:"seats"`
}
