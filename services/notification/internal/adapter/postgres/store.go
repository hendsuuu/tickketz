package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/mail"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"tickketz/pkg/events"
	"tickketz/services/notification/internal/app"
)

const Durable = "notification"

var Subjects = []string{events.SubjectBookingPaid, events.SubjectBookingRefundRequired}

type Store struct{ pool *pgxpool.Pool }

func NewStore(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

// Handler hanya mencatat email. Pengirimannya terpisah, supaya server email yang
// lambat tidak menahan pesan.
func (s *Store) Handler(ctx context.Context, tx pgx.Tx, subject string, data []byte) error {
	var target struct {
		BookingID    uuid.UUID `json:"booking_id"`
		ContactEmail string    `json:"contact_email"`
	}
	if err := json.Unmarshal(data, &target); err != nil {
		return err
	}
	// Pembeli virtual memakai domain .invalid, yang tidak pernah punya kotak surat (RFC 2606).
	if strings.HasSuffix(target.ContactEmail, ".invalid") {
		return nil
	}
	if addr, err := mail.ParseAddress(target.ContactEmail); err != nil || addr.Address != target.ContactEmail {
		return errors.New("alamat email tidak valid")
	}
	kind := app.KindTicket
	if subject == events.SubjectBookingRefundRequired {
		kind = app.KindRefundNotice
	}
	_, err := tx.Exec(ctx, `
INSERT INTO deliveries (booking_id, kind, recipient, payload)
VALUES ($1, $2, $3, $4) ON CONFLICT DO NOTHING`, target.BookingID, kind, target.ContactEmail, data)
	if err != nil {
		return fmt.Errorf("menyimpan email: %w", err)
	}
	return nil
}

func (s *Store) Claim(ctx context.Context, limit int) ([]app.Delivery, error) {
	rows, _ := s.pool.Query(ctx, `
UPDATE deliveries d
SET attempts = attempts + 1,
    next_attempt = now() + least(30 * power(2, attempts), 3600) * interval '1 second'
FROM (
  SELECT booking_id, kind FROM deliveries
  WHERE sent_at IS NULL AND next_attempt <= now()
  ORDER BY next_attempt LIMIT $1
  FOR UPDATE SKIP LOCKED) due
WHERE d.booking_id = due.booking_id AND d.kind = due.kind
RETURNING d.booking_id, d.kind, d.recipient, d.payload`, limit)
	due, err := pgx.CollectRows(rows, pgx.RowToStructByPos[app.Delivery])
	if err != nil {
		return nil, fmt.Errorf("mengambil email: %w", err)
	}
	return due, nil
}

func (s *Store) MarkSent(ctx context.Context, bookingID uuid.UUID, kind string) error {
	_, err := s.pool.Exec(ctx, `UPDATE deliveries SET sent_at = now(), payload = NULL WHERE booking_id = $1 AND kind = $2`, bookingID, kind)
	return err
}
