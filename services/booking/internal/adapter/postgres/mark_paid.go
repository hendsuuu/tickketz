package postgres

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"tickketz/pkg/events"
	"tickketz/pkg/outbox"
	"tickketz/services/booking/internal/domain"
)

const (
	markPaid = `
UPDATE bookings b SET status = 'paid', updated_at = now()
FROM sales s
WHERE b.id = $1 AND b.status = 'pending_payment' AND s.event_id = b.event_id
RETURNING b.event_id, b.contact_email, s.title, s.venue, s.starts_at`

	sellSeats = `
UPDATE seats SET status = 'sold', version = version + 1
WHERE booking_id = $1
RETURNING seat_id, version`

	issueTicket = `
UPDATE booking_seats SET ticket_code = $3
WHERE booking_id = $1 AND seat_id = $2
RETURNING label`
)

func (s *Store) MarkPaid(ctx context.Context, tx pgx.Tx, bookingID uuid.UUID) error {
	paid := events.BookingPaid{BookingID: bookingID}
	err := tx.QueryRow(ctx, markPaid, bookingID).
		Scan(&paid.EventID, &paid.ContactEmail, &paid.EventTitle, &paid.Venue, &paid.StartsAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return refundIfClosed(ctx, tx, bookingID)
	}
	if err != nil {
		return fmt.Errorf("menandai paid: %w", err)
	}

	rows, _ := tx.Query(ctx, sellSeats, bookingID)
	changes, err := pgx.CollectRows(rows, seatChange("sold"))
	if err != nil {
		return fmt.Errorf("menjual kursi: %w", err)
	}

	for _, c := range changes {
		t := events.Ticket{Code: rand.Text()} // acak, minimal 128 bit
		if err := tx.QueryRow(ctx, issueTicket, bookingID, c.SeatID, t.Code).Scan(&t.SeatLabel); err != nil {
			return fmt.Errorf("menerbitkan tiket: %w", err)
		}
		paid.Tickets = append(paid.Tickets, t)
	}

	if err := outbox.Enqueue(ctx, tx, events.SubjectBookingPaid, paid); err != nil {
		return err
	}
	return outbox.Enqueue(ctx, tx, events.SeatChangedSubject(paid.EventID), events.SeatChanged{Seats: changes})
}

func refundIfClosed(ctx context.Context, tx pgx.Tx, bookingID uuid.UUID) error {
	var status domain.Status
	refund := events.RefundRequired{BookingID: bookingID}
	err := tx.QueryRow(ctx, `
SELECT b.status::text, b.contact_email, s.title
FROM bookings b JOIN sales s ON s.event_id = b.event_id
WHERE b.id = $1`, bookingID).Scan(&status, &refund.ContactEmail, &refund.EventTitle)
	if err != nil {
		return fmt.Errorf("membaca booking: %w", err)
	}
	if status == domain.StatusPaid {
		return nil
	}
	return outbox.Enqueue(ctx, tx, events.SubjectBookingRefundRequired, refund)
}
