package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"tickketz/pkg/events"
	"tickketz/pkg/outbox"
	"tickketz/services/event/internal/domain"
)

type Store struct{ pool *pgxpool.Pool }

func NewStore(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

func (s *Store) Create(ctx context.Context, e domain.Event, seats []domain.Seat) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `
INSERT INTO events (id, title, venue, starts_at, sale_opens_at, max_seats_per_user, simulation)
VALUES ($1, $2, $3, $4, $5, $6, $7)`,
			e.ID, e.Title, e.Venue, e.StartsAt, e.SaleOpensAt, e.MaxSeatsPerUser, e.Simulation)
		if err != nil {
			return fmt.Errorf("menyimpan konser: %w", err)
		}
		_, err = tx.CopyFrom(ctx, pgx.Identifier{"sections"},
			[]string{"id", "event_id", "position", "name", "price_idr"},
			pgx.CopyFromSlice(len(e.Sections), func(i int) ([]any, error) {
				sec := e.Sections[i]
				return []any{sec.ID, e.ID, i + 1, sec.Name, sec.PriceIDR}, nil
			}))
		if err != nil {
			return fmt.Errorf("menyimpan seksi: %w", err)
		}
		_, err = tx.CopyFrom(ctx, pgx.Identifier{"seats"},
			[]string{"id", "event_id", "section_id", "label", "row_no", "col_no"},
			pgx.CopyFromSlice(len(seats), func(i int) ([]any, error) {
				seat := seats[i]
				return []any{seat.ID, e.ID, seat.SectionID, seat.Label, seat.Row, seat.Col}, nil
			}))
		if err != nil {
			return fmt.Errorf("menyimpan kursi: %w", err)
		}
		return nil
	})
}

func (s *Store) Publish(ctx context.Context, id uuid.UUID) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		msg := events.EventPublished{EventID: id}
		var status string
		var started bool
		err := tx.QueryRow(ctx, `
SELECT status::text, starts_at <= now(), title, venue, starts_at, sale_opens_at, max_seats_per_user
FROM events WHERE id = $1 FOR UPDATE`, id).
			Scan(&status, &started, &msg.Title, &msg.Venue, &msg.StartsAt, &msg.SaleOpensAt, &msg.MaxSeats)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			return domain.ErrNotFound
		case err != nil:
			return fmt.Errorf("membaca konser: %w", err)
		case status != string(domain.StatusDraft):
			return domain.ErrAlreadyPublished
		case started:
			return domain.ErrAlreadyStarted
		}

		if _, err := tx.Exec(ctx, `UPDATE events SET status = 'published' WHERE id = $1`, id); err != nil {
			return fmt.Errorf("mempublikasikan konser: %w", err)
		}
		seats, err := listSeats(ctx, tx, id)
		if err != nil {
			return err
		}
		for _, seat := range seats {
			msg.Seats = append(msg.Seats, events.PublishedSeat{SeatID: seat.ID, Label: seat.Label, PriceIDR: seat.PriceIDR})
		}
		return outbox.Enqueue(ctx, tx, events.SubjectEventPublished, msg)
	})
}

const selectEvents = `
SELECT e.id, e.title, e.venue, e.starts_at, e.sale_opens_at, e.max_seats_per_user, e.status::text, e.simulation,
       s.id, s.name, s.price_idr, (SELECT count(*) FROM seats WHERE seats.section_id = s.id)
FROM events e
JOIN sections s ON s.event_id = e.id
`

func (s *Store) List(ctx context.Context, includeDrafts bool) ([]domain.Event, error) {
	query := selectEvents + `
WHERE e.id IN (
  SELECT id FROM events
  WHERE status = 'published' AND NOT simulation AND starts_at > now()
  ORDER BY starts_at LIMIT 100)
ORDER BY e.starts_at, e.id, s.position`
	if includeDrafts {
		query = selectEvents + `
WHERE e.id IN (SELECT id FROM events WHERE NOT simulation ORDER BY created_at DESC LIMIT 200)
ORDER BY e.created_at DESC, e.id, s.position`
	}
	return s.query(ctx, query)
}

func (s *Store) Get(ctx context.Context, id uuid.UUID, includeDrafts bool) (domain.Event, error) {
	found, err := s.query(ctx, selectEvents+`
WHERE e.id = $1 AND (e.status = 'published' OR $2)
ORDER BY s.position`, id, includeDrafts)
	if err != nil {
		return domain.Event{}, err
	}
	if len(found) == 0 {
		return domain.Event{}, domain.ErrNotFound
	}
	return found[0], nil
}

func (s *Store) query(ctx context.Context, sql string, args ...any) ([]domain.Event, error) {
	rows, _ := s.pool.Query(ctx, sql, args...)
	var out []domain.Event
	var e domain.Event
	var sec domain.Section
	_, err := pgx.ForEachRow(rows, []any{
		&e.ID, &e.Title, &e.Venue, &e.StartsAt, &e.SaleOpensAt, &e.MaxSeatsPerUser, &e.Status, &e.Simulation,
		&sec.ID, &sec.Name, &sec.PriceIDR, &sec.SeatCount,
	}, func() error {
		if len(out) == 0 || out[len(out)-1].ID != e.ID {
			next := e
			next.Sections = nil
			out = append(out, next)
		}
		last := &out[len(out)-1]
		last.Sections = append(last.Sections, sec)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("membaca konser: %w", err)
	}
	return out, nil
}

func (s *Store) ListSeats(ctx context.Context, eventID uuid.UUID) ([]domain.Seat, error) {
	if _, err := s.Get(ctx, eventID, false); err != nil {
		return nil, err
	}
	return listSeats(ctx, s.pool, eventID)
}

type querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

func listSeats(ctx context.Context, q querier, eventID uuid.UUID) ([]domain.Seat, error) {
	rows, _ := q.Query(ctx, `
SELECT s.id, s.section_id, s.label, s.row_no, s.col_no, sec.price_idr
FROM seats s JOIN sections sec ON sec.id = s.section_id
WHERE s.event_id = $1
ORDER BY s.row_no, s.col_no`, eventID)
	seats, err := pgx.CollectRows(rows, pgx.RowToStructByPos[domain.Seat])
	if err != nil {
		return nil, fmt.Errorf("membaca denah: %w", err)
	}
	return seats, nil
}

func (s *Store) IsEmpty(ctx context.Context) (bool, error) {
	var empty bool
	err := s.pool.QueryRow(ctx, `SELECT NOT EXISTS (SELECT 1 FROM events WHERE NOT simulation)`).Scan(&empty)
	return empty, err
}
