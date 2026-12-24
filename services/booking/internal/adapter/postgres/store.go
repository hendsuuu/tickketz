package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"tickketz/pkg/events"
	"tickketz/services/booking/internal/domain"
)

type Store struct{ pool *pgxpool.Pool }

func NewStore(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

const selectBookings = `
SELECT b.id, b.user_id, b.event_id, s.title, b.status::text, b.total_idr, b.expires_at, b.created_at,
       bs.seat_id, bs.label, bs.price_idr
FROM bookings b
JOIN sales s ON s.event_id = b.event_id
JOIN booking_seats bs ON bs.booking_id = b.id
`

func (s *Store) queryBookings(ctx context.Context, sql string, args ...any) ([]domain.Booking, error) {
	rows, _ := s.pool.Query(ctx, sql, args...)
	var out []domain.Booking
	var b domain.Booking
	var seat domain.Seat
	_, err := pgx.ForEachRow(rows, []any{
		&b.ID, &b.UserID, &b.EventID, &b.EventTitle, &b.Status, &b.TotalIDR, &b.ExpiresAt, &b.CreatedAt,
		&seat.ID, &seat.Label, &seat.PriceIDR,
	}, func() error {
		if len(out) == 0 || out[len(out)-1].ID != b.ID {
			next := b
			next.Seats = nil
			out = append(out, next)
		}
		last := &out[len(out)-1]
		last.Seats = append(last.Seats, seat)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("membaca booking: %w", err)
	}
	return out, nil
}

func (s *Store) FindByIdempotencyKey(ctx context.Context, userID uuid.UUID, key string) (domain.Booking, bool, error) {
	found, err := s.queryBookings(ctx, selectBookings+`
WHERE b.user_id = $1 AND b.idempotency_key = $2 ORDER BY bs.label`, userID, key)
	if err != nil || len(found) == 0 {
		return domain.Booking{}, false, err
	}
	return found[0], true, nil
}

// Get menganggap booking milik orang lain tidak ada, supaya keberadaannya tidak bocor.
func (s *Store) Get(ctx context.Context, bookingID, userID uuid.UUID) (domain.Booking, error) {
	found, err := s.queryBookings(ctx, selectBookings+`
WHERE b.id = $1 AND b.user_id = $2 ORDER BY bs.label`, bookingID, userID)
	if err != nil {
		return domain.Booking{}, err
	}
	if len(found) == 0 {
		return domain.Booking{}, domain.ErrBookingNotFound
	}
	return found[0], nil
}

func (s *Store) List(ctx context.Context, userID uuid.UUID) ([]domain.Booking, error) {
	return s.queryBookings(ctx, selectBookings+`
WHERE b.id IN (SELECT id FROM bookings WHERE user_id = $1 ORDER BY created_at DESC LIMIT 50)
ORDER BY b.created_at DESC, b.id, bs.label`, userID)
}

func (s *Store) Sale(ctx context.Context, eventID uuid.UUID) (domain.Sale, error) {
	var sale domain.Sale
	err := s.pool.QueryRow(ctx, `
SELECT opens_at, starts_at,
       (SELECT count(*) FROM seats WHERE event_id = $1 AND status = 'available')
FROM sales WHERE event_id = $1`, eventID).Scan(&sale.OpensAt, &sale.StartsAt, &sale.SeatsAvailable)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Sale{}, domain.ErrEventNotFound
	}
	if err != nil {
		return domain.Sale{}, fmt.Errorf("membaca penjualan: %w", err)
	}
	return sale, nil
}

func (s *Store) SeatStates(ctx context.Context, eventID uuid.UUID) ([]domain.SeatState, error) {
	rows, _ := s.pool.Query(ctx, `SELECT seat_id, status::text, version FROM seats WHERE event_id = $1`, eventID)
	states, err := pgx.CollectRows(rows, pgx.RowToStructByPos[domain.SeatState])
	if err != nil {
		return nil, fmt.Errorf("membaca status kursi: %w", err)
	}
	return states, nil
}

const selectTickets = `
SELECT bs.ticket_code, b.event_id, s.title, s.venue, s.starts_at, bs.label
FROM booking_seats bs
JOIN bookings b ON b.id = bs.booking_id
JOIN sales s ON s.event_id = b.event_id
`

func (s *Store) Tickets(ctx context.Context, bookingID, userID uuid.UUID) ([]domain.Ticket, error) {
	if _, err := s.Get(ctx, bookingID, userID); err != nil {
		return nil, err
	}
	rows, _ := s.pool.Query(ctx, selectTickets+`
WHERE bs.booking_id = $1 AND bs.ticket_code IS NOT NULL ORDER BY bs.label`, bookingID)
	tickets, err := pgx.CollectRows(rows, pgx.RowToStructByPos[domain.Ticket])
	if err != nil {
		return nil, fmt.Errorf("membaca tiket: %w", err)
	}
	return tickets, nil
}

func (s *Store) Ticket(ctx context.Context, code string) (domain.Ticket, error) {
	rows, _ := s.pool.Query(ctx, selectTickets+`WHERE bs.ticket_code = $1`, code)
	ticket, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[domain.Ticket])
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Ticket{}, domain.ErrTicketNotFound
	}
	if err != nil {
		return domain.Ticket{}, fmt.Errorf("membaca tiket: %w", err)
	}
	return ticket, nil
}

func (s *Store) Stats(ctx context.Context, eventID uuid.UUID) (domain.Stats, error) {
	var st domain.Stats
	err := s.pool.QueryRow(ctx, `
SELECT count(*) FILTER (WHERE status = 'available'),
       count(*) FILTER (WHERE status = 'held'),
       count(*) FILTER (WHERE status = 'sold'),
       (SELECT count(*) FROM (
          SELECT bs.seat_id
          FROM booking_seats bs JOIN bookings b ON b.id = bs.booking_id
          WHERE b.event_id = $1 AND b.status IN ('pending_payment', 'paid')
          GROUP BY bs.seat_id HAVING count(*) > 1) ganda),
       (SELECT coalesce(sum(total_idr), 0)::bigint FROM bookings WHERE event_id = $1 AND status = 'paid')
FROM seats WHERE event_id = $1`, eventID).
		Scan(&st.Available, &st.Held, &st.Sold, &st.DoubleBooked, &st.RevenueIDR)
	if err != nil {
		return domain.Stats{}, fmt.Errorf("menghitung penjualan: %w", err)
	}
	return st, nil
}

func (s *Store) OpenSale(ctx context.Context, tx pgx.Tx, e events.EventPublished) error {
	tag, err := tx.Exec(ctx, `
INSERT INTO sales (event_id, title, venue, starts_at, opens_at, max_seats)
VALUES ($1, $2, $3, $4, $5, $6) ON CONFLICT DO NOTHING`,
		e.EventID, e.Title, e.Venue, e.StartsAt, e.SaleOpensAt, e.MaxSeats)
	if err != nil {
		return fmt.Errorf("menyimpan penjualan: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return nil
	}
	_, err = tx.CopyFrom(ctx, pgx.Identifier{"seats"}, []string{"event_id", "seat_id", "label", "price_idr"},
		pgx.CopyFromSlice(len(e.Seats), func(i int) ([]any, error) {
			seat := e.Seats[i]
			return []any{e.EventID, seat.SeatID, seat.Label, seat.PriceIDR}, nil
		}))
	if err != nil {
		return fmt.Errorf("menyimpan kursi: %w", err)
	}
	return nil
}
