package integration

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"

	"tickketz/pkg/bus"
	"tickketz/pkg/events"
	"tickketz/pkg/inbox"
	"tickketz/pkg/outbox"
	"tickketz/pkg/testkit"
	"tickketz/services/booking/internal/adapter/consumer"
	"tickketz/services/booking/internal/adapter/postgres"
	"tickketz/services/booking/internal/adapter/redisqueue"
	"tickketz/services/booking/internal/app"
	"tickketz/services/booking/internal/domain"
	"tickketz/services/booking/migrations"
)

type world struct {
	pool  *pgxpool.Pool
	js    jetstream.JetStream
	nc    *nats.Conn
	store *postgres.Store
	queue *redisqueue.Queue
	svc   *app.Service
	event events.EventPublished
}

func start(t *testing.T, seats, capacity int) *world {
	t.Parallel()
	t.Helper()
	w := &world{pool: testkit.Postgres(t, migrations.Files)}
	w.nc, w.js = testkit.NATS(t)
	w.store = postgres.NewStore(w.pool)
	w.queue = redisqueue.New(testkit.Redis(t), capacity, time.Minute)
	w.svc = app.NewService(w.store, w.queue, time.Minute)

	cons, err := bus.Consumer(t.Context(), w.js, consumer.Durable, consumer.Subjects...)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	var wg sync.WaitGroup
	wg.Go(func() { _ = inbox.Consume(ctx, cons, w.pool, consumer.Handler(w.store)) })
	wg.Go(func() { _ = outbox.Relay(ctx, w.pool, w.js) })
	t.Cleanup(func() { cancel(); wg.Wait() })

	w.event = events.EventPublished{
		EventID: uuid.New(), Title: "Konser Uji", Venue: "Aula", MaxSeats: 4,
		StartsAt: time.Now().Add(time.Hour), SaleOpensAt: time.Now().Add(-time.Hour),
	}
	for i := range seats {
		w.event.Seats = append(w.event.Seats, events.PublishedSeat{SeatID: uuid.New(), Label: fmt.Sprintf("A-%d", i+1), PriceIDR: 50_000})
	}
	w.publish(t, events.SubjectEventPublished, uuid.NewString(), w.event)
	testkit.Eventually(t, 5*time.Second, "penjualan dibuka", func() bool {
		s, err := w.store.Sale(t.Context(), w.event.EventID)
		return err == nil && s.SeatsAvailable == seats
	})
	return w
}

func (w *world) publish(t *testing.T, subject, msgID string, payload any) {
	t.Helper()
	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	w.publishRaw(t, subject, msgID, body)
}

func (w *world) publishRaw(t *testing.T, subject, msgID string, body []byte) {
	t.Helper()
	msg := nats.NewMsg(subject)
	msg.Data = body
	msg.Header.Set(jetstream.MsgIDHeader, msgID)
	if _, err := w.js.PublishMsg(t.Context(), msg); err != nil {
		t.Fatal(err)
	}
}

func (w *world) command(user uuid.UUID, seats ...int) app.CreateCommand {
	cmd := app.CreateCommand{UserID: user, EventID: w.event.EventID, ContactEmail: "a@example.test", IdempotencyKey: uuid.NewString()}
	for _, i := range seats {
		cmd.SeatIDs = append(cmd.SeatIDs, w.event.Seats[i].SeatID)
	}
	return cmd
}

func (w *world) admit(t *testing.T, user uuid.UUID) {
	t.Helper()
	if _, err := w.svc.JoinQueue(t.Context(), w.event.EventID, user); err != nil {
		t.Fatal(err)
	}
	if _, err := w.queue.Admit(t.Context(), w.event.EventID); err != nil {
		t.Fatal(err)
	}
}

func TestAlurLengkap(t *testing.T) {
	w := start(t, 10, 100)
	sub, err := w.nc.SubscribeSync(events.SeatChangedPrefix + "*")
	if err != nil {
		t.Fatal(err)
	}
	user := uuid.New()
	cmd := w.command(user, 0, 1)

	if _, err := w.svc.CreateBooking(t.Context(), cmd); !errors.Is(err, domain.ErrNotAdmitted) {
		t.Fatalf("tanpa antre: %v", err)
	}
	w.admit(t, user)
	b, err := w.svc.CreateBooking(t.Context(), cmd)
	if err != nil {
		t.Fatal(err)
	}

	// Percobaan ulang memberi booking yang sama walau gilirannya sudah dilepas.
	again, err := w.svc.CreateBooking(t.Context(), cmd)
	if err != nil || again.ID != b.ID {
		t.Fatalf("percobaan ulang: %v (%v)", again.ID, err)
	}
	reused := cmd
	reused.SeatIDs = w.command(user, 5).SeatIDs
	if _, err := w.svc.CreateBooking(t.Context(), reused); !errors.Is(err, domain.ErrKeyReused) {
		t.Fatalf("kunci dipakai ulang: %v", err)
	}

	msg, err := sub.NextMsg(3 * time.Second)
	if err != nil {
		t.Fatalf("perubahan kursi tidak terkirim: %v", err)
	}
	var change events.SeatChanged
	if err := json.Unmarshal(msg.Data, &change); err != nil || len(change.Seats) != 2 || change.Seats[0].Status != "held" {
		t.Fatalf("isi perubahan: %+v (%v)", change, err)
	}

	pay := events.Payment{PaymentID: uuid.New(), BookingID: b.ID, AmountIDR: b.TotalIDR}
	id := uuid.NewString()
	w.publish(t, events.SubjectPaymentSucceeded, id, pay)
	testkit.Eventually(t, 5*time.Second, "booking lunas", func() bool {
		got, err := w.svc.Get(t.Context(), b.ID, user)
		return err == nil && got.Status == domain.StatusPaid
	})
	tickets, err := w.svc.Tickets(t.Context(), b.ID, user)
	if err != nil || len(tickets) != 2 {
		t.Fatalf("tiket: %v (%v)", tickets, err)
	}
}

// Klik ganda mengirim beberapa request dengan kunci yang sama secara bersamaan.
func TestKlikGanda(t *testing.T) {
	w := start(t, 4, 100)
	user := uuid.New()
	w.admit(t, user)
	cmd := w.command(user, 0)
	var wg sync.WaitGroup
	got := make([]uuid.UUID, 20)
	for i := range got {
		wg.Go(func() {
			b, err := w.svc.CreateBooking(context.Background(), cmd)
			if err != nil && !errors.Is(err, domain.ErrNotAdmitted) {
				t.Errorf("request %d: %v", i, err)
			}
			got[i] = b.ID
		})
	}
	wg.Wait()
	list, err := w.svc.List(t.Context(), user)
	if err != nil || len(list) != 1 {
		t.Fatalf("%d booking (%v)", len(list), err)
	}
	for i, id := range got {
		if id != list[0].ID {
			t.Errorf("request %d mendapat %s", i, id)
		}
	}
}

func TestPesanDobelDanPesanRusak(t *testing.T) {
	w := start(t, 2, 100)
	user := uuid.New()
	w.admit(t, user)
	b, err := w.svc.CreateBooking(t.Context(), w.command(user, 0))
	if err != nil {
		t.Fatal(err)
	}
	w.publishRaw(t, events.SubjectPaymentSucceeded, "rusak", []byte("{bukan json"))
	w.publish(t, events.SubjectPaymentSucceeded, "bayar", events.Payment{BookingID: b.ID})
	testkit.Eventually(t, 5*time.Second, "pesan rusak tidak menahan pesan lain", func() bool {
		got, err := w.svc.Get(t.Context(), b.ID, user)
		return err == nil && got.Status == domain.StatusPaid
	})

	// Pesan sama dengan ID sama diproses inbox sekali, walau NATS mengirimnya lagi.
	calls := 0
	handler := func(ctx context.Context, tx pgx.Tx, _ string, _ []byte) error { calls++; return nil }
	stream, err := w.js.Stream(t.Context(), "TICKKETZ")
	if err != nil {
		t.Fatal(err)
	}
	for _, durable := range []string{"uji-1", "uji-2"} { // dua consumer membaca pesan yang sama dari awal
		cons, err := stream.CreateOrUpdateConsumer(t.Context(), jetstream.ConsumerConfig{Durable: durable, FilterSubject: events.SubjectPaymentSucceeded, AckPolicy: jetstream.AckExplicitPolicy})
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(t.Context(), 500*time.Millisecond)
		_ = inbox.Consume(ctx, cons, w.pool, handler)
		cancel()
	}
	if calls != 1 { // "bayar" sudah tercatat, "rusak" belum pernah berhasil
		t.Fatalf("handler dipanggil %d kali, seharusnya 1", calls)
	}
}

func TestAntrean(t *testing.T) {
	w := start(t, 4, 2)
	users := make([]uuid.UUID, 5)
	for i := range users {
		users[i] = uuid.New()
		turn, err := w.svc.JoinQueue(t.Context(), w.event.EventID, users[i])
		if err != nil || turn.Position != int64(i+1) || !turn.AdmittedUntil.IsZero() {
			t.Fatalf("orang ke-%d: %+v (%v)", i+1, turn, err)
		}
	}
	if turn, _ := w.svc.JoinQueue(t.Context(), w.event.EventID, users[4]); turn.Position != 5 {
		t.Fatalf("refresh mengubah posisi menjadi %d", turn.Position)
	}
	admitted, err := w.queue.Admit(t.Context(), w.event.EventID)
	if err != nil || len(admitted) != 2 || admitted[0] != users[0].String() || admitted[1] != users[1].String() {
		t.Fatalf("giliran: %v (%v)", admitted, err)
	}
	if turn, _ := w.svc.JoinQueue(t.Context(), w.event.EventID, users[2]); turn.Position != 1 {
		t.Fatalf("posisi setelah maju: %d", turn.Position)
	}
	if more, _ := w.queue.Admit(t.Context(), w.event.EventID); len(more) != 0 {
		t.Fatalf("melebihi kapasitas: %v", more)
	}
	if err := w.svc.LeaveQueue(t.Context(), w.event.EventID, users[0]); err != nil {
		t.Fatal(err)
	}
	if more, _ := w.queue.Admit(t.Context(), w.event.EventID); len(more) != 1 || more[0] != users[2].String() {
		t.Fatalf("setelah satu keluar: %v", more)
	}
	st, err := w.svc.Stats(t.Context(), w.event.EventID)
	if err != nil || st.Waiting != 2 || st.Active != 2 {
		t.Fatalf("statistik antrean: %+v (%v)", st, err)
	}
}
