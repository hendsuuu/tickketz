package postgres_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"tickketz/pkg/events"
	"tickketz/pkg/testkit"
	"tickketz/services/booking/internal/adapter/postgres"
	"tickketz/services/booking/internal/app"
	"tickketz/services/booking/internal/domain"
	"tickketz/services/booking/migrations"
)

type fixture struct {
	pool    *pgxpool.Pool
	store   *postgres.Store
	eventID uuid.UUID
	seats   []uuid.UUID
}

func setup(t *testing.T, seats int) fixture {
	t.Parallel()
	t.Helper()
	pool := testkit.Postgres(t, migrations.Files)
	f := fixture{pool: pool, store: postgres.NewStore(pool), eventID: uuid.New()}
	e := events.EventPublished{
		EventID: f.eventID, Title: "Konser Uji", Venue: "Aula", MaxSeats: 4,
		StartsAt: time.Now().Add(time.Hour), SaleOpensAt: time.Now().Add(-time.Hour),
	}
	for i := range seats {
		id := uuid.New()
		f.seats = append(f.seats, id)
		e.Seats = append(e.Seats, events.PublishedSeat{SeatID: id, Label: fmt.Sprintf("A-%d", i+1), PriceIDR: 100_000})
	}
	f.tx(t, func(tx pgx.Tx) error { return f.store.OpenSale(t.Context(), tx, e) })
	return f
}

func (f fixture) tx(t *testing.T, fn func(pgx.Tx) error) {
	t.Helper()
	if err := pgx.BeginFunc(t.Context(), f.pool, fn); err != nil {
		t.Fatal(err)
	}
}

func (f fixture) hold(t *testing.T, user uuid.UUID, holdFor time.Duration, seats ...uuid.UUID) (domain.Booking, error) {
	t.Helper()
	return f.store.HoldSeats(t.Context(), app.CreateCommand{
		UserID: user, EventID: f.eventID, ContactEmail: "pembeli@example.test",
		SeatIDs: seats, IdempotencyKey: uuid.NewString(),
	}, holdFor)
}

func (f fixture) mustHold(t *testing.T, holdFor time.Duration, seats ...uuid.UUID) domain.Booking {
	t.Helper()
	b, err := f.hold(t, uuid.New(), holdFor, seats...)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func (f fixture) count(t *testing.T, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := f.pool.QueryRow(t.Context(), sql, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func (f fixture) messages(t *testing.T, subject string) int {
	t.Helper()
	return f.count(t, `SELECT count(*) FROM outbox WHERE subject = $1`, subject)
}

func (f fixture) stats(t *testing.T) domain.Stats {
	t.Helper()
	st, err := f.store.Stats(t.Context(), f.eventID)
	if err != nil {
		t.Fatal(err)
	}
	return st
}

func TestHoldSeats_TidakAdaKursiGanda(t *testing.T) {
	f := setup(t, 100)
	var wg sync.WaitGroup
	var won atomic.Int64
	start := make(chan struct{})
	for range 1000 {
		wg.Go(func() {
			<-start
			a := rand.IntN(len(f.seats))
			b := (a + 1 + rand.IntN(len(f.seats)-1)) % len(f.seats)
			_, err := f.hold(t, uuid.New(), time.Minute, f.seats[a], f.seats[b])
			switch {
			case err == nil:
				won.Add(1)
			case !errors.Is(err, domain.ErrSeatTaken):
				t.Errorf("error tak terduga: %v", err)
			}
		})
	}
	close(start)
	wg.Wait()

	st := f.stats(t)
	if st.Held != int(won.Load())*2 || st.Held+st.Available != 100 || st.DoubleBooked != 0 || won.Load() < 30 {
		t.Fatalf("menang %d, statistik %+v", won.Load(), st)
	}
	if n := f.count(t, `SELECT count(*) FROM bookings`); n != int(won.Load()) {
		t.Fatalf("%d booking tersimpan, seharusnya %d", n, won.Load())
	}
}

func TestHoldSeats_SemuaAtauTidakSamaSekali(t *testing.T) {
	f := setup(t, 3)
	f.mustHold(t, time.Minute, f.seats[1])
	_, err := f.hold(t, uuid.New(), time.Minute, f.seats...)
	if !errors.Is(err, domain.ErrSeatTaken) {
		t.Fatalf("hasil %v", err)
	}
	if st := f.stats(t); st.Held != 1 || st.Available != 2 {
		t.Fatalf("ada kursi yang tertahan sebagian: %+v", st)
	}
}

func TestHoldSeats_KursiKonserLain(t *testing.T) {
	f := setup(t, 2)
	_, err := f.hold(t, uuid.New(), time.Minute, uuid.New())
	if !errors.Is(err, domain.ErrSeatTaken) {
		t.Fatalf("kursi di luar konser diterima: %v", err)
	}
}

func TestHoldSeats_WaktuPenjualan(t *testing.T) {
	f := setup(t, 1)
	for sql, want := range map[string]error{
		`UPDATE sales SET opens_at = now() + interval '1 minute'`:                                        domain.ErrSaleNotOpen,
		`UPDATE sales SET opens_at = now() - interval '1 hour', starts_at = now() - interval '1 minute'`: domain.ErrSaleClosed,
	} {
		if _, err := f.pool.Exec(t.Context(), sql); err != nil {
			t.Fatal(err)
		}
		if _, err := f.hold(t, uuid.New(), time.Minute, f.seats[0]); !errors.Is(err, want) {
			t.Errorf("hasil %v, seharusnya %v", err, want)
		}
	}
}

func TestHoldSeats_SatuBookingAktifDanBatasKursi(t *testing.T) {
	f := setup(t, 10)
	user := uuid.New()
	first, err := f.hold(t, user, time.Minute, f.seats[0:3]...)
	if err != nil {
		t.Fatal(err)
	}
	if first.TotalIDR != 300_000 || len(first.Seats) != 3 || first.EventTitle != "Konser Uji" {
		t.Fatalf("booking salah: %+v", first)
	}
	if _, err := f.hold(t, user, time.Minute, f.seats[4]); !errors.Is(err, domain.ErrActiveBooking) {
		t.Fatalf("booking kedua: %v", err)
	}
	f.tx(t, func(tx pgx.Tx) error { return f.store.MarkPaid(t.Context(), tx, first.ID) })
	if _, err := f.hold(t, user, time.Minute, f.seats[4:6]...); !errors.Is(err, domain.ErrSeatLimit) {
		t.Fatalf("melewati batas: %v", err)
	}
	if _, err := f.hold(t, user, time.Minute, f.seats[4]); err != nil {
		t.Fatalf("masih di dalam batas: %v", err)
	}
}

func TestExpire_MelepasKursiSekali(t *testing.T) {
	f := setup(t, 6)
	for i := range 3 {
		f.mustHold(t, time.Millisecond, f.seats[i*2:i*2+2]...)
	}
	time.Sleep(20 * time.Millisecond)
	var total atomic.Int64
	var wg sync.WaitGroup
	for range 5 {
		wg.Go(func() {
			n, err := f.store.ExpireDue(context.Background(), 100)
			if err != nil {
				t.Error(err)
			}
			total.Add(int64(n))
		})
	}
	wg.Wait()
	if st := f.stats(t); total.Load() != 3 || st.Available != 6 {
		t.Fatalf("expired %d, statistik %+v", total.Load(), st)
	}
	if n := f.messages(t, events.SubjectBookingExpired); n != 3 {
		t.Fatalf("%d pesan booking.expired", n)
	}
	// Kursi yang dilepas bisa dibeli lagi dan versinya terus naik.
	b := f.mustHold(t, time.Minute, f.seats[0])
	if v := f.count(t, `SELECT version FROM seats WHERE booking_id = $1`, b.ID); v != 3 {
		t.Fatalf("versi kursi %d, seharusnya 3", v)
	}
}

func TestMarkPaid_MenerbitkanTiket(t *testing.T) {
	f := setup(t, 4)
	h := f.mustHold(t, time.Minute, f.seats[0:2]...)
	for range 2 { // pesan kedua tidak boleh berpengaruh
		f.tx(t, func(tx pgx.Tx) error { return f.store.MarkPaid(t.Context(), tx, h.ID) })
	}
	if n := f.messages(t, events.SubjectBookingPaid); n != 1 {
		t.Fatalf("%d pesan booking.paid", n)
	}
	if n := f.messages(t, events.SubjectBookingRefundRequired); n != 0 {
		t.Fatalf("%d refund padahal sudah dibayar", n)
	}
	var raw []byte
	if err := f.pool.QueryRow(t.Context(), `SELECT payload FROM outbox WHERE subject = $1`, events.SubjectBookingPaid).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	var paid events.BookingPaid
	if err := json.Unmarshal(raw, &paid); err != nil || len(paid.Tickets) != 2 || paid.EventTitle != "Konser Uji" || paid.Tickets[0].SeatLabel == "" {
		t.Fatalf("isi pesan salah: %+v (%v)", paid, err)
	}

	tickets, err := f.store.Tickets(t.Context(), h.ID, h.UserID)
	if err != nil || len(tickets) != 2 || tickets[0].Code == tickets[1].Code || len(tickets[0].Code) < 26 {
		t.Fatalf("tiket salah: %+v (%v)", tickets, err)
	}
	if got, err := f.store.Ticket(t.Context(), tickets[0].Code); err != nil || got.SeatLabel != tickets[0].SeatLabel {
		t.Fatalf("membuka tiket: %+v (%v)", got, err)
	}
	if _, err := f.store.Ticket(t.Context(), "tidak-ada"); !errors.Is(err, domain.ErrTicketNotFound) {
		t.Fatalf("kode asal diterima: %v", err)
	}
	if err := f.store.Cancel(t.Context(), h.ID, h.UserID); !errors.Is(err, domain.ErrNotCancellable) {
		t.Fatalf("booking lunas bisa dibatalkan: %v", err)
	}
	if st := f.stats(t); st.Sold != 2 || st.RevenueIDR != 200_000 {
		t.Fatalf("statistik %+v", st)
	}
}

func TestMarkPaid_UangTelatDikembalikan(t *testing.T) {
	f := setup(t, 1)
	late := f.mustHold(t, time.Millisecond, f.seats[0])
	time.Sleep(10 * time.Millisecond)
	if n, err := f.store.ExpireDue(t.Context(), 10); err != nil || n != 1 {
		t.Fatalf("expire %d (%v)", n, err)
	}
	next := f.mustHold(t, time.Minute, f.seats[0])
	f.tx(t, func(tx pgx.Tx) error { return f.store.MarkPaid(t.Context(), tx, late.ID) })
	if n := f.messages(t, events.SubjectBookingRefundRequired); n != 1 {
		t.Fatalf("%d pesan refund", n)
	}
	if n := f.count(t, `SELECT count(*) FROM seats WHERE booking_id = $1 AND status = 'held'`, next.ID); n != 1 {
		t.Fatal("kursi direbut kembali dari pemilik barunya")
	}
}

// Pembayaran dan batas waktu berebut booking yang sama; tepat satu yang menang.
func TestBayarLawanExpired(t *testing.T) {
	f := setup(t, 100)
	bookings := make([]uuid.UUID, 100)
	for i := range bookings {
		bookings[i] = f.mustHold(t, time.Millisecond, f.seats[i]).ID
	}
	time.Sleep(10 * time.Millisecond)
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			for {
				n, err := f.store.ExpireDue(context.Background(), 5)
				if err != nil {
					t.Error(err)
				}
				if n == 0 {
					return
				}
			}
		})
	}
	for _, id := range bookings {
		wg.Go(func() {
			if err := pgx.BeginFunc(context.Background(), f.pool, func(tx pgx.Tx) error { return f.store.MarkPaid(context.Background(), tx, id) }); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()

	st := f.stats(t)
	paid, refunds := f.messages(t, events.SubjectBookingPaid), f.messages(t, events.SubjectBookingRefundRequired)
	if st.Sold != paid || paid+refunds != 100 || st.Available != refunds || st.Held != 0 || st.DoubleBooked != 0 {
		t.Fatalf("lunas %d, refund %d, statistik %+v", paid, refunds, st)
	}
}

func TestCancel_HanyaPemilik(t *testing.T) {
	f := setup(t, 1)
	h := f.mustHold(t, time.Minute, f.seats[0])
	stranger := uuid.New()
	if err := f.store.Cancel(t.Context(), h.ID, stranger); !errors.Is(err, domain.ErrBookingNotFound) {
		t.Fatalf("orang lain membatalkan: %v", err)
	}
	if _, err := f.store.Get(t.Context(), h.ID, stranger); !errors.Is(err, domain.ErrBookingNotFound) {
		t.Fatalf("orang lain membaca: %v", err)
	}
	if _, err := f.store.Tickets(t.Context(), h.ID, stranger); !errors.Is(err, domain.ErrBookingNotFound) {
		t.Fatalf("orang lain membaca tiket: %v", err)
	}
	if list, err := f.store.List(t.Context(), stranger); err != nil || len(list) != 0 {
		t.Fatalf("daftar milik orang lain: %v (%v)", list, err)
	}
	for range 2 { // membatalkan dua kali tetap berhasil
		if err := f.store.Cancel(t.Context(), h.ID, h.UserID); err != nil {
			t.Fatal(err)
		}
	}
	if n := f.messages(t, events.SubjectBookingCancelled); n != 1 {
		t.Fatalf("%d pesan booking.cancelled", n)
	}
	if st := f.stats(t); st.Available != 1 {
		t.Fatalf("kursi tidak dilepas: %+v", st)
	}
}

func TestCancelUnpaid(t *testing.T) {
	f := setup(t, 1)
	h := f.mustHold(t, time.Minute, f.seats[0])
	f.tx(t, func(tx pgx.Tx) error { return f.store.CancelUnpaid(t.Context(), tx, h.ID) })
	b, err := f.store.Get(t.Context(), h.ID, h.UserID)
	if err != nil || b.Status != domain.StatusCancelled {
		t.Fatalf("status %s (%v)", b.Status, err)
	}
}
