package consumer

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5"

	"tickketz/pkg/events"
	"tickketz/pkg/inbox"
	"tickketz/services/payment/internal/adapter/postgres"
)

const Durable = "payment"

var Subjects = []string{
	events.SubjectBookingCreated, events.SubjectBookingExpired,
	events.SubjectBookingCancelled, events.SubjectBookingRefundRequired,
}

func Handler(store *postgres.Store) inbox.Handler {
	return func(ctx context.Context, tx pgx.Tx, subject string, data []byte) error {
		if subject == events.SubjectBookingRefundRequired {
			var r events.RefundRequired
			if err := json.Unmarshal(data, &r); err != nil {
				return err
			}
			return store.RequestRefund(ctx, tx, r.BookingID)
		}

		var b events.Booking
		if err := json.Unmarshal(data, &b); err != nil {
			return err
		}
		switch subject {
		case events.SubjectBookingCreated:
			return store.Open(ctx, tx, b)
		case events.SubjectBookingExpired, events.SubjectBookingCancelled:
			return store.Void(ctx, tx, b)
		}
		return fmt.Errorf("subject %q tidak dikenal", subject)
	}
}
