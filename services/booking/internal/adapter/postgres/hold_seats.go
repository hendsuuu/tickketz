package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"tickketz/pkg/dbx"
	"tickketz/pkg/events"
	"tickketz/pkg/outbox"
	"tickketz/services/booking/internal/app"
	"tickketz/services/booking/internal/domain"
)

const (
	selectSale = `SELECT opens_at, starts_at, max_seats, title FROM sales WHERE event_id = $1`

	insertBooking = `
INSERT INTO bookings (id, user_id, event_id, contact_email, idempotency_key, expires_at)
VALUES ($1, $2, $3, $4, $5, now() + $6::interval)
ON CONFLICT ON CONSTRAINT bookings_idempotency DO NOTHING`

	countPaidSeats = `
SELECT count(*)
FROM booking_seats bs
JOIN bookings b ON b.id = bs.booking_id
WHERE b.user_id = $1 AND b.event_id = $2 AND b.status = 'paid'`

	// Urutan kunci yang selalu sama mencegah deadlock antar-transaksi.
	lockSeats = `
SELECT seat_id FROM seats
WHERE event_id = $1 AND seat_id = ANY($2) AND status = 'available'
ORDER BY seat_id
FOR UPDATE`

	markHeld = `
WITH held AS (
  UPDATE seats
  SET status = 'held', booking_id = $3, version = version + 1
  WHERE event_id = $1 AND seat_id = ANY($2)
  RETURNING seat_id, label, price_idr, version
), line AS (
  INSERT INTO booking_seats (booking_id, seat_id, label, price_idr)
  SELECT $3, seat_id, label, price_idr FROM held
)
SELECT seat_id, label, price_idr, version FROM held ORDER BY label`

	setTotal = `UPDATE bookings SET total_idr = $2 WHERE id = $1 RETURNING expires_at, created_at`
)

type heldSeat struct {
	ID       uuid.UUID
	Label    string
	PriceIDR int64
	Version  int64
}

func (s *Store) HoldSeats(ctx context.Context, cmd app.CreateCommand, holdFor time.Duration) (domain.Booking, error) {
	b := domain.Booking{
		ID: uuid.Must(uuid.NewV7()), UserID: cmd.UserID, EventID: cmd.EventID, Status: domain.StatusPendingPayment,
	}

	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var sale domain.Sale
		var maxSeats int
		err := tx.QueryRow(ctx, selectSale, b.EventID).Scan(&sale.OpensAt, &sale.StartsAt, &maxSeats, &b.EventTitle)
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.ErrEventNotFound
		}
		if err != nil {
			return fmt.Errorf("membaca penjualan: %w", err)
		}
		if err := sale.CheckOpen(time.Now()); err != nil {
			return err
		}

		tag, err := tx.Exec(ctx, insertBooking,
			b.ID, b.UserID, b.EventID, cmd.ContactEmail, cmd.IdempotencyKey, holdFor)
		if dbx.ViolatesConstraint(err, "bookings_one_active") {
			return domain.ErrActiveBooking
		}
		if err != nil {
			return fmt.Errorf("menyimpan booking: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return domain.ErrActiveBooking // kembarannya sudah tersimpan
		}

		var paid int
		if err := tx.QueryRow(ctx, countPaidSeats, b.UserID, b.EventID).Scan(&paid); err != nil {
			return fmt.Errorf("menghitung kursi terbayar: %w", err)
		}
		if paid+len(cmd.SeatIDs) > maxSeats {
			return domain.ErrSeatLimit
		}

		rows, _ := tx.Query(ctx, lockSeats, b.EventID, cmd.SeatIDs)
		locked, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
		if err != nil {
			return fmt.Errorf("mengunci kursi: %w", err)
		}
		if len(locked) != len(cmd.SeatIDs) {
			return domain.ErrSeatTaken // rollback: tidak ada kursi yang tertahan sebagian
		}

		rows, _ = tx.Query(ctx, markHeld, b.EventID, cmd.SeatIDs, b.ID)
		held, err := pgx.CollectRows(rows, pgx.RowToStructByPos[heldSeat])
		if err != nil {
			return fmt.Errorf("menahan kursi: %w", err)
		}

		changes := make([]events.SeatChange, 0, len(held))
		for _, seat := range held {
			b.TotalIDR += seat.PriceIDR
			b.Seats = append(b.Seats, domain.Seat{ID: seat.ID, Label: seat.Label, PriceIDR: seat.PriceIDR})
			changes = append(changes, events.SeatChange{SeatID: seat.ID, Status: "held", Version: seat.Version})
		}
		if err := tx.QueryRow(ctx, setTotal, b.ID, b.TotalIDR).Scan(&b.ExpiresAt, &b.CreatedAt); err != nil {
			return fmt.Errorf("menyimpan total: %w", err)
		}

		if err := outbox.Enqueue(ctx, tx, events.SubjectBookingCreated, events.Booking{
			BookingID: b.ID, UserID: b.UserID, EventID: b.EventID, TotalIDR: b.TotalIDR, ExpiresAt: b.ExpiresAt,
		}); err != nil {
			return err
		}
		return outbox.Enqueue(ctx, tx, events.SeatChangedSubject(b.EventID), events.SeatChanged{Seats: changes})
	})
	if err != nil {
		return domain.Booking{}, err
	}
	return b, nil
}
