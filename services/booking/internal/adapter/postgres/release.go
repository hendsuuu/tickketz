package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"

	"tickketz/pkg/events"
	"tickketz/pkg/outbox"
	"tickketz/pkg/worker"
	"tickketz/services/booking/internal/domain"
)

const (
	expireBatch = 100

	expireDue = `
WITH due AS (
  SELECT id FROM bookings
  WHERE status = 'pending_payment' AND expires_at <= now()
  ORDER BY expires_at
  LIMIT $1
  FOR UPDATE SKIP LOCKED
)
UPDATE bookings b
SET status = 'expired', updated_at = now()
FROM due
WHERE b.id = due.id
RETURNING b.id, b.user_id, b.event_id, b.total_idr, b.expires_at`

	cancelPending = `
UPDATE bookings SET status = 'cancelled', updated_at = now()
WHERE id = $1 AND status = 'pending_payment' AND ($2::uuid IS NULL OR user_id = $2)
RETURNING id, user_id, event_id, total_idr, expires_at`

	releaseSeats = `
UPDATE seats
SET status = 'available', booking_id = NULL, version = version + 1
WHERE booking_id = $1
RETURNING seat_id, version`
)

var expiryLag = promauto.NewHistogram(prometheus.HistogramOpts{
	Name:    "booking_expiry_lag_seconds",
	Help:    "Jarak antara batas bayar dan saat kursi benar-benar dilepas.",
	Buckets: []float64{0.5, 1, 2, 3, 5, 10, 30, 60},
})

func (s *Store) RunExpirer(ctx context.Context) error {
	return worker.Every(ctx, "pelepas-kursi", 2*time.Second, func(ctx context.Context) (bool, error) {
		n, err := s.ExpireDue(ctx, expireBatch)
		return n == expireBatch, err
	})
}

func (s *Store) ExpireDue(ctx context.Context, limit int) (int, error) {
	var expired []events.Booking
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		rows, _ := tx.Query(ctx, expireDue, limit)
		var err error
		expired, err = pgx.CollectRows(rows, pgx.RowToStructByPos[events.Booking])
		if err != nil {
			return fmt.Errorf("menandai expired: %w", err)
		}
		for _, b := range expired {
			if err := release(ctx, tx, b, events.SubjectBookingExpired); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	for _, b := range expired {
		expiryLag.Observe(max(time.Since(b.ExpiresAt).Seconds(), 0))
	}
	return len(expired), nil
}

func (s *Store) Cancel(ctx context.Context, bookingID, userID uuid.UUID) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		cancelled, err := cancelBooking(ctx, tx, bookingID, &userID)
		if err != nil || cancelled {
			return err
		}
		var status domain.Status
		err = tx.QueryRow(ctx, `SELECT status::text FROM bookings WHERE id = $1 AND user_id = $2`, bookingID, userID).Scan(&status)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			return domain.ErrBookingNotFound
		case err != nil:
			return fmt.Errorf("membaca booking: %w", err)
		case status == domain.StatusCancelled:
			return nil
		}
		return domain.ErrNotCancellable
	})
}

func (s *Store) CancelUnpaid(ctx context.Context, tx pgx.Tx, bookingID uuid.UUID) error {
	_, err := cancelBooking(ctx, tx, bookingID, nil)
	return err
}

func cancelBooking(ctx context.Context, tx pgx.Tx, bookingID uuid.UUID, userID *uuid.UUID) (bool, error) {
	rows, _ := tx.Query(ctx, cancelPending, bookingID, userID)
	b, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[events.Booking])
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("membatalkan booking: %w", err)
	}
	return true, release(ctx, tx, b, events.SubjectBookingCancelled)
}

func release(ctx context.Context, tx pgx.Tx, b events.Booking, subject string) error {
	rows, _ := tx.Query(ctx, releaseSeats, b.BookingID)
	changes, err := pgx.CollectRows(rows, seatChange("available"))
	if err != nil {
		return fmt.Errorf("melepas kursi: %w", err)
	}
	if err := outbox.Enqueue(ctx, tx, subject, b); err != nil {
		return err
	}
	return outbox.Enqueue(ctx, tx, events.SeatChangedSubject(b.EventID), events.SeatChanged{Seats: changes})
}

func seatChange(status string) pgx.RowToFunc[events.SeatChange] {
	return func(row pgx.CollectableRow) (events.SeatChange, error) {
		c := events.SeatChange{Status: status}
		err := row.Scan(&c.SeatID, &c.Version)
		return c, err
	}
}
