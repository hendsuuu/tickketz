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
	"tickketz/services/payment/internal/domain"
)

type Store struct {
	pool     *pgxpool.Pool
	provider string
}

func NewStore(pool *pgxpool.Pool, provider string) *Store {
	return &Store{pool: pool, provider: provider}
}

const columns = `id, booking_id, user_id, amount_idr, status::text,
  coalesce(provider_ref, ''), coalesce(redirect_url, ''), expires_at`

type querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

func one(ctx context.Context, q querier, missing error, sql string, args ...any) (domain.Payment, error) {
	rows, _ := q.Query(ctx, sql, args...)
	p, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[domain.Payment])
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Payment{}, missing
	}
	if err != nil {
		return domain.Payment{}, fmt.Errorf("membaca tagihan: %w", err)
	}
	return p, nil
}

func (s *Store) Find(ctx context.Context, bookingID, userID uuid.UUID) (domain.Payment, error) {
	return one(ctx, s.pool, domain.ErrNotReady,
		`SELECT `+columns+` FROM payments WHERE booking_id = $1 AND user_id = $2`, bookingID, userID)
}

// SaveCharge menyimpan halaman bayar yang pertama selesai dibuat. Bila dua
// permintaan berbarengan, keduanya mendapat tautan yang sama.
func (s *Store) SaveCharge(ctx context.Context, paymentID uuid.UUID, c domain.Charge) (domain.Payment, error) {
	return one(ctx, s.pool, domain.ErrNotReady, `
UPDATE payments
SET provider_ref = coalesce(provider_ref, $2), redirect_url = coalesce(redirect_url, $3), updated_at = now()
WHERE id = $1
RETURNING `+columns, paymentID, c.Ref, c.RedirectURL)
}

func (s *Store) SettleOwned(ctx context.Context, bookingID, userID uuid.UUID, success bool) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		p, err := one(ctx, tx, domain.ErrNotReady,
			`SELECT `+columns+` FROM payments WHERE booking_id = $1 AND user_id = $2 FOR UPDATE`, bookingID, userID)
		if err != nil {
			return err
		}
		changed, err := settle(ctx, tx, p, success)
		if err != nil || changed {
			return err
		}
		if success && p.Status == domain.StatusSucceeded {
			return nil // tombol ditekan dua kali
		}
		return domain.ErrClosed
	})
}

func (s *Store) SettleNotified(ctx context.Context, n domain.Notification, body []byte) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		p, err := one(ctx, tx, domain.ErrUnknownReference,
			`SELECT `+columns+` FROM payments WHERE provider_ref = $1 FOR UPDATE`, n.Ref)
		if err != nil {
			return err
		}
		if n.AmountIDR != p.AmountIDR {
			return domain.ErrAmountMismatch
		}
		tag, err := tx.Exec(ctx, `
INSERT INTO provider_notifications (dedupe_key, payment_id, payload)
VALUES ($1, $2, $3) ON CONFLICT DO NOTHING`, n.DedupeKey, p.ID, body)
		if err != nil {
			return fmt.Errorf("mencatat notifikasi: %w", err)
		}
		if tag.RowsAffected() == 0 || n.Outcome == domain.OutcomeIgnored {
			return nil
		}
		_, err = settle(ctx, tx, p, n.Outcome == domain.OutcomeSuccess)
		return err
	})
}

func settle(ctx context.Context, tx pgx.Tx, p domain.Payment, success bool) (bool, error) {
	next, changed := p.Settle(success)
	if !changed {
		return false, nil
	}
	_, err := tx.Exec(ctx, `UPDATE payments SET status = $2::text::payment_status, updated_at = now() WHERE id = $1`, p.ID, string(next))
	if err != nil {
		return false, fmt.Errorf("mengubah status tagihan: %w", err)
	}
	subject := events.SubjectPaymentFailed
	if success {
		subject = events.SubjectPaymentSucceeded
	}
	return true, outbox.Enqueue(ctx, tx, subject, events.Payment{PaymentID: p.ID, BookingID: p.BookingID, AmountIDR: p.AmountIDR})
}

func (s *Store) Open(ctx context.Context, tx pgx.Tx, b events.Booking) error {
	_, err := tx.Exec(ctx, `
INSERT INTO payments (id, booking_id, user_id, amount_idr, provider, expires_at)
VALUES ($1, $2, $3, $4, $5, $6)
ON CONFLICT (booking_id) DO NOTHING`,
		uuid.Must(uuid.NewV7()), b.BookingID, b.UserID, b.TotalIDR, s.provider, b.ExpiresAt)
	if err != nil {
		return fmt.Errorf("menyimpan tagihan: %w", err)
	}
	return nil
}

func (s *Store) Void(ctx context.Context, tx pgx.Tx, b events.Booking) error {
	// Kabar penutupan bisa tiba lebih dulu. Barisnya dibuat di sini supaya kabar
	// pembuatan yang menyusul tidak membuka tagihan baru.
	if err := s.Open(ctx, tx, b); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `
UPDATE payments SET status = 'voided', updated_at = now()
WHERE booking_id = $1 AND status = 'pending'`, b.BookingID)
	if err != nil {
		return fmt.Errorf("menutup tagihan: %w", err)
	}
	return nil
}

func (s *Store) RequestRefund(ctx context.Context, tx pgx.Tx, bookingID uuid.UUID) error {
	_, err := tx.Exec(ctx, `
UPDATE payments SET status = 'refund_pending', refund_after = now(), updated_at = now()
WHERE booking_id = $1 AND status = 'succeeded'`, bookingID)
	if err != nil {
		return fmt.Errorf("meminta refund: %w", err)
	}
	return nil
}

// ClaimRefunds mengambil refund yang siap dan sekaligus menjadwalkan percobaan
// berikutnya, sehingga dua worker tidak mengerjakan refund yang sama.
func (s *Store) ClaimRefunds(ctx context.Context, limit int) ([]domain.Payment, error) {
	rows, _ := s.pool.Query(ctx, `
UPDATE payments
SET refund_attempts = refund_attempts + 1,
    refund_after = now() + least(30 * power(2, refund_attempts), 3600) * interval '1 second'
WHERE id IN (
  SELECT id FROM payments
  WHERE status = 'refund_pending' AND refund_after <= now()
  ORDER BY refund_after LIMIT $1
  FOR UPDATE SKIP LOCKED)
RETURNING `+columns, limit)
	due, err := pgx.CollectRows(rows, pgx.RowToStructByPos[domain.Payment])
	if err != nil {
		return nil, fmt.Errorf("mengambil refund: %w", err)
	}
	return due, nil
}

func (s *Store) MarkRefunded(ctx context.Context, paymentID uuid.UUID) error {
	_, err := s.pool.Exec(ctx, `UPDATE payments SET status = 'refunded', updated_at = now() WHERE id = $1 AND status = 'refund_pending'`, paymentID)
	return err
}
