package postgres_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"tickketz/pkg/events"
	"tickketz/pkg/testkit"
	"tickketz/services/notification/internal/adapter/postgres"
	"tickketz/services/notification/internal/app"
	"tickketz/services/notification/migrations"
)

type fakeMailer struct {
	tickets, refunds int
	err              error
}

func (m *fakeMailer) SendTickets(_ context.Context, _ string, p events.BookingPaid) error {
	if m.err == nil {
		m.tickets += len(p.Tickets)
	}
	return m.err
}

func (m *fakeMailer) SendRefundNotice(context.Context, string, events.RefundRequired) error {
	if m.err == nil {
		m.refunds++
	}
	return m.err
}

func TestEmailTerkirimSekali(t *testing.T) {
	pool := testkit.Postgres(t, migrations.Files)
	store := postgres.NewStore(pool)
	mailer := &fakeMailer{}
	svc := app.NewService(store, mailer)
	deliver := func(subject string, payload any) error {
		body, _ := json.Marshal(payload)
		return pgx.BeginFunc(t.Context(), pool, func(tx pgx.Tx) error { return store.Handler(t.Context(), tx, subject, body) })
	}

	paid := events.BookingPaid{BookingID: uuid.New(), ContactEmail: "a@example.test", Tickets: []events.Ticket{{Code: "X"}, {Code: "Y"}}}
	for range 2 {
		if err := deliver(events.SubjectBookingPaid, paid); err != nil {
			t.Fatal(err)
		}
	}
	if err := deliver(events.SubjectBookingRefundRequired, events.RefundRequired{BookingID: paid.BookingID, ContactEmail: "a@example.test"}); err != nil {
		t.Fatal(err)
	}
	if err := deliver(events.SubjectBookingPaid, events.BookingPaid{BookingID: uuid.New(), ContactEmail: "pembeli-1@simulasi.invalid"}); err != nil {
		t.Fatal(err)
	}
	if err := deliver(events.SubjectBookingPaid, events.BookingPaid{BookingID: uuid.New(), ContactEmail: "a@example.test\r\nBcc: b@example.test"}); err == nil {
		t.Fatal("alamat dengan baris baru diterima")
	}

	mailer.err = errors.New("smtp mati")
	if n, err := svc.SendDue(t.Context()); n != 0 || err != nil {
		t.Fatalf("saat smtp mati: %d (%v)", n, err)
	}
	mailer.err = nil
	if n, _ := svc.SendDue(t.Context()); n != 0 {
		t.Fatal("dicoba lagi tanpa jeda")
	}
	if _, err := pool.Exec(t.Context(), `UPDATE deliveries SET next_attempt = now()`); err != nil {
		t.Fatal(err)
	}
	if n, err := svc.SendDue(t.Context()); n != 2 || err != nil {
		t.Fatalf("terkirim %d (%v)", n, err)
	}
	if n, _ := svc.SendDue(t.Context()); n != 0 || mailer.tickets != 2 || mailer.refunds != 1 {
		t.Fatalf("email dobel: %+v", mailer)
	}
	var leftover int
	if err := pool.QueryRow(t.Context(), `SELECT count(*) FROM deliveries WHERE payload IS NOT NULL`).Scan(&leftover); err != nil || leftover != 0 {
		t.Fatalf("%d kode tiket masih tersimpan (%v)", leftover, err)
	}
}
