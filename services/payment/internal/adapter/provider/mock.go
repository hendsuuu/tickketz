package provider

import (
	"context"
	"log/slog"

	"tickketz/services/payment/internal/domain"
)

type Mock struct{}

func (Mock) Name() string { return "mock" }

func (Mock) CreateCharge(_ context.Context, p domain.Payment) (domain.Charge, error) {
	return domain.Charge{Ref: "mock-" + p.ID.String(), RedirectURL: "/mock-payment/" + p.BookingID.String()}, nil
}

func (Mock) ParseNotification([]byte) (domain.Notification, error) {
	return domain.Notification{}, domain.ErrMockDisabled // mode tiruan tidak menerima webhook
}

func (Mock) Refund(ctx context.Context, p domain.Payment) error {
	slog.InfoContext(ctx, "refund tiruan", "payment_id", p.ID)
	return nil
}
