package app

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"tickketz/pkg/worker"
	"tickketz/services/payment/internal/domain"
)

type Store interface {
	Find(ctx context.Context, bookingID, userID uuid.UUID) (domain.Payment, error)
	SaveCharge(ctx context.Context, paymentID uuid.UUID, c domain.Charge) (domain.Payment, error)
	SettleOwned(ctx context.Context, bookingID, userID uuid.UUID, success bool) error
	SettleNotified(ctx context.Context, n domain.Notification, body []byte) error
	ClaimRefunds(ctx context.Context, limit int) ([]domain.Payment, error)
	MarkRefunded(ctx context.Context, paymentID uuid.UUID) error
}

type Service struct {
	store    Store
	provider domain.Provider
}

func NewService(store Store, provider domain.Provider) *Service {
	return &Service{store: store, provider: provider}
}

// Payment membuat halaman bayar saat tagihan pertama kali dibuka, di luar transaksi
// database, supaya penyedia yang lambat tidak menahan koneksi.
func (s *Service) Payment(ctx context.Context, bookingID, userID uuid.UUID) (domain.Payment, error) {
	p, err := s.store.Find(ctx, bookingID, userID)
	if err != nil {
		return domain.Payment{}, err
	}
	if p.RedirectURL != "" || p.Status != domain.StatusPending || !time.Now().Before(p.ExpiresAt) {
		return p, nil
	}
	charge, err := s.provider.CreateCharge(ctx, p)
	if err != nil {
		return domain.Payment{}, err
	}
	return s.store.SaveCharge(ctx, p.ID, charge)
}

func (s *Service) CompleteMock(ctx context.Context, bookingID, userID uuid.UUID, success bool) error {
	if s.provider.Name() != "mock" {
		return domain.ErrMockDisabled
	}
	return s.store.SettleOwned(ctx, bookingID, userID, success)
}

func (s *Service) HandleNotification(ctx context.Context, body []byte) error {
	n, err := s.provider.ParseNotification(body)
	if err != nil {
		return err
	}
	return s.store.SettleNotified(ctx, n, body)
}

func (s *Service) RunRefunder(ctx context.Context) error {
	return worker.Every(ctx, "refund", 2*time.Second, func(ctx context.Context) (bool, error) {
		n, err := s.RefundDue(ctx)
		return n > 0, err
	})
}

func (s *Service) RefundDue(ctx context.Context) (int, error) {
	due, err := s.store.ClaimRefunds(ctx, 10)
	if err != nil {
		return 0, err
	}
	done := 0
	for _, p := range due {
		if err := s.provider.Refund(ctx, p); err != nil {
			slog.ErrorContext(ctx, "refund gagal, akan dicoba lagi", "payment_id", p.ID, "error", err)
			continue
		}
		if err := s.store.MarkRefunded(ctx, p.ID); err != nil {
			return done, fmt.Errorf("mencatat refund: %w", err)
		}
		done++
	}
	return done, nil
}
