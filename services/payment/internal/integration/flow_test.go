package integration

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"tickketz/pkg/events"
	"tickketz/pkg/testkit"
	"tickketz/services/payment/internal/adapter/consumer"
	"tickketz/services/payment/internal/adapter/postgres"
	"tickketz/services/payment/internal/adapter/provider"
	"tickketz/services/payment/internal/app"
	"tickketz/services/payment/internal/domain"
	"tickketz/services/payment/migrations"
)

// fakeProvider meniru penyedia sungguhan yang mengirim webhook.
type fakeProvider struct {
	charges     atomic.Int64
	refunds     atomic.Int64
	failRefunds atomic.Bool
}

func (*fakeProvider) Name() string { return "fake" }

func (f *fakeProvider) CreateCharge(_ context.Context, p domain.Payment) (domain.Charge, error) {
	f.charges.Add(1)
	ref := p.ID.String() + "-" + uuid.NewString()
	return domain.Charge{Ref: ref, RedirectURL: "https://bayar.example.test/" + ref}, nil
}

func (*fakeProvider) ParseNotification(body []byte) (domain.Notification, error) {
	var n domain.Notification
	return n, json.Unmarshal(body, &n)
}

func (f *fakeProvider) Refund(context.Context, domain.Payment) error {
	if f.failRefunds.Load() {
		return errors.New("penyedia sedang gangguan")
	}
	f.refunds.Add(1)
	return nil
}

type world struct {
	pool     *pgxpool.Pool
	svc      *app.Service
	provider *fakeProvider
	booking  events.Booking
}

func start(t *testing.T) *world {
	t.Helper()
	t.Parallel()
	w := &world{pool: testkit.Postgres(t, migrations.Files), provider: &fakeProvider{}}
	w.svc = app.NewService(postgres.NewStore(w.pool, "fake"), w.provider)
	w.booking = events.Booking{BookingID: uuid.New(), UserID: uuid.New(), EventID: uuid.New(), TotalIDR: 250_000, ExpiresAt: time.Now().Add(time.Minute)}
	return w
}

func (w *world) deliver(t *testing.T, subject string, payload any) {
	t.Helper()
	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	handle := consumer.Handler(postgres.NewStore(w.pool, "fake"))
	if err := pgx.BeginFunc(t.Context(), w.pool, func(tx pgx.Tx) error { return handle(t.Context(), tx, subject, body) }); err != nil {
		t.Fatal(err)
	}
}

func (w *world) payment(t *testing.T) domain.Payment {
	t.Helper()
	p, err := w.svc.Payment(t.Context(), w.booking.BookingID, w.booking.UserID)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func (w *world) notify(t *testing.T, n domain.Notification) error {
	t.Helper()
	body, err := json.Marshal(n)
	if err != nil {
		t.Fatal(err)
	}
	return w.svc.HandleNotification(t.Context(), body)
}

func (w *world) messages(t *testing.T, subject string) (n int) {
	t.Helper()
	if err := w.pool.QueryRow(t.Context(), `SELECT count(*) FROM outbox WHERE subject = $1`, subject).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestTagihanDibuatSekaliDanHanyaUntukPemilik(t *testing.T) {
	w := start(t)
	if _, err := w.svc.Payment(t.Context(), w.booking.BookingID, w.booking.UserID); !errors.Is(err, domain.ErrNotReady) {
		t.Fatalf("sebelum pesan tiba: %v", err)
	}
	w.deliver(t, events.SubjectBookingCreated, w.booking)
	w.deliver(t, events.SubjectBookingCreated, w.booking)
	if _, err := w.svc.Payment(t.Context(), w.booking.BookingID, uuid.New()); !errors.Is(err, domain.ErrNotReady) {
		t.Fatalf("orang lain membuka tagihan: %v", err)
	}

	var wg sync.WaitGroup
	urls := make([]string, 10)
	for i := range urls {
		wg.Go(func() {
			p, err := w.svc.Payment(context.Background(), w.booking.BookingID, w.booking.UserID)
			if err != nil {
				t.Error(err)
			}
			urls[i] = p.RedirectURL
		})
	}
	wg.Wait()
	for _, u := range urls {
		if u == "" || u != urls[0] {
			t.Fatalf("tautan berbeda: %v", urls)
		}
	}
	before := w.provider.charges.Load()
	w.payment(t)
	if w.provider.charges.Load() != before {
		t.Fatal("tagihan dibuat lagi padahal sudah ada")
	}
}

func TestNotifikasi(t *testing.T) {
	w := start(t)
	w.deliver(t, events.SubjectBookingCreated, w.booking)
	p := w.payment(t)

	if err := w.notify(t, domain.Notification{DedupeKey: "a", Ref: "asal", AmountIDR: p.AmountIDR, Outcome: domain.OutcomeSuccess}); !errors.Is(err, domain.ErrUnknownReference) {
		t.Fatalf("ref tidak dikenal: %v", err)
	}
	if err := w.notify(t, domain.Notification{DedupeKey: "b", Ref: p.ProviderRef, AmountIDR: 1, Outcome: domain.OutcomeSuccess}); !errors.Is(err, domain.ErrAmountMismatch) {
		t.Fatalf("jumlah salah: %v", err)
	}
	if err := w.notify(t, domain.Notification{DedupeKey: "c", Ref: p.ProviderRef, AmountIDR: p.AmountIDR}); err != nil {
		t.Fatal(err)
	}
	if got := w.payment(t); got.Status != domain.StatusPending {
		t.Fatalf("status berubah menjadi %s", got.Status)
	}

	var wg sync.WaitGroup
	for range 10 { // penyedia sering mengirim kabar yang sama berkali-kali
		wg.Go(func() {
			if err := w.notify(t, domain.Notification{DedupeKey: "d", Ref: p.ProviderRef, AmountIDR: p.AmountIDR, Outcome: domain.OutcomeSuccess}); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if n := w.messages(t, events.SubjectPaymentSucceeded); n != 1 || w.payment(t).Status != domain.StatusSucceeded {
		t.Fatalf("%d pesan payment.succeeded", n)
	}
	if err := w.notify(t, domain.Notification{DedupeKey: "e", Ref: p.ProviderRef, AmountIDR: p.AmountIDR, Outcome: domain.OutcomeFailure}); err != nil {
		t.Fatal(err)
	}
	if n := w.messages(t, events.SubjectPaymentFailed); n != 0 {
		t.Fatal("kabar gagal membatalkan uang yang sudah masuk")
	}
}

func TestPesanTerbalikMenutupTagihan(t *testing.T) {
	w := start(t)
	w.deliver(t, events.SubjectBookingExpired, w.booking)
	w.deliver(t, events.SubjectBookingCreated, w.booking)
	if p := w.payment(t); p.Status != domain.StatusVoided || p.RedirectURL != "" || w.provider.charges.Load() != 0 {
		t.Fatalf("tagihan %+v", p)
	}
}

func TestUangTelatDikembalikan(t *testing.T) {
	w := start(t)
	w.deliver(t, events.SubjectBookingCreated, w.booking)
	p := w.payment(t)
	w.deliver(t, events.SubjectBookingExpired, w.booking)
	if err := w.notify(t, domain.Notification{DedupeKey: "x", Ref: p.ProviderRef, AmountIDR: p.AmountIDR, Outcome: domain.OutcomeSuccess}); err != nil {
		t.Fatal(err)
	}
	if n := w.messages(t, events.SubjectPaymentSucceeded); n != 1 {
		t.Fatalf("%d pesan payment.succeeded", n)
	}

	w.provider.failRefunds.Store(true)
	w.deliver(t, events.SubjectBookingRefundRequired, events.RefundRequired{BookingID: w.booking.BookingID})
	if n, err := w.svc.RefundDue(t.Context()); err != nil || n != 0 {
		t.Fatalf("refund saat gangguan: %d (%v)", n, err)
	}
	if got := w.payment(t); got.Status != domain.StatusRefundPending {
		t.Fatalf("status %s", got.Status)
	}
	w.provider.failRefunds.Store(false)
	if n, _ := w.svc.RefundDue(t.Context()); n != 0 {
		t.Fatal("refund dicoba lagi tanpa jeda")
	}
	if _, err := w.pool.Exec(t.Context(), `UPDATE payments SET refund_after = now()`); err != nil {
		t.Fatal(err)
	}
	if n, err := w.svc.RefundDue(t.Context()); err != nil || n != 1 || w.provider.refunds.Load() != 1 {
		t.Fatalf("refund: %d (%v)", n, err)
	}
	if got := w.payment(t); got.Status != domain.StatusRefunded {
		t.Fatalf("status %s", got.Status)
	}
	w.deliver(t, events.SubjectBookingRefundRequired, events.RefundRequired{BookingID: w.booking.BookingID})
	if n, _ := w.svc.RefundDue(t.Context()); n != 0 {
		t.Fatal("uang dikembalikan dua kali")
	}
}

func TestPembayaranTiruan(t *testing.T) {
	w := start(t)
	w.deliver(t, events.SubjectBookingCreated, w.booking)
	if err := w.svc.CompleteMock(t.Context(), w.booking.BookingID, w.booking.UserID, true); !errors.Is(err, domain.ErrMockDisabled) {
		t.Fatalf("jalan pintas terbuka di mode asli: %v", err)
	}
	mock := app.NewService(postgres.NewStore(w.pool, "mock"), provider.Mock{})
	if err := mock.CompleteMock(t.Context(), w.booking.BookingID, uuid.New(), true); !errors.Is(err, domain.ErrNotReady) {
		t.Fatalf("orang lain membayar: %v", err)
	}
	for range 2 {
		if err := mock.CompleteMock(t.Context(), w.booking.BookingID, w.booking.UserID, true); err != nil {
			t.Fatal(err)
		}
	}
	if err := mock.CompleteMock(t.Context(), w.booking.BookingID, w.booking.UserID, false); !errors.Is(err, domain.ErrClosed) {
		t.Fatalf("tagihan lunas digagalkan: %v", err)
	}
	if n := w.messages(t, events.SubjectPaymentSucceeded); n != 1 {
		t.Fatalf("%d pesan payment.succeeded", n)
	}
}
