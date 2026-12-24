package consumer

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5"

	"tickketz/pkg/events"
	"tickketz/pkg/inbox"
	"tickketz/services/booking/internal/adapter/postgres"
)

const Durable = "booking"

var Subjects = []string{events.SubjectEventPublished, events.SubjectPaymentSucceeded, events.SubjectPaymentFailed}

func Handler(store *postgres.Store) inbox.Handler {
	return func(ctx context.Context, tx pgx.Tx, subject string, data []byte) error {
		switch subject {
		case events.SubjectEventPublished:
			var e events.EventPublished
			if err := json.Unmarshal(data, &e); err != nil {
				return err
			}
			return store.OpenSale(ctx, tx, e)

		case events.SubjectPaymentSucceeded, events.SubjectPaymentFailed:
			var p events.Payment
			if err := json.Unmarshal(data, &p); err != nil {
				return err
			}
			if subject == events.SubjectPaymentSucceeded {
				return store.MarkPaid(ctx, tx, p.BookingID)
			}
			return store.CancelUnpaid(ctx, tx, p.BookingID)
		}
		return fmt.Errorf("subject %q tidak dikenal", subject)
	}
}
