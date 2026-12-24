package postgres_test

import (
	"encoding/json"
	"errors"
	"testing"
	"time"

	"tickketz/pkg/events"
	"tickketz/pkg/testkit"
	"tickketz/services/event/internal/adapter/postgres"
	"tickketz/services/event/internal/app"
	"tickketz/services/event/internal/domain"
	"tickketz/services/event/migrations"
)

func TestAlurKonser(t *testing.T) {
	pool := testkit.Postgres(t, migrations.Files)
	store := postgres.NewStore(pool)
	svc := app.NewService(store)
	draft := domain.Draft{
		Title: "Konser Uji", Venue: "Aula Besar", StartsAt: time.Now().AddDate(0, 0, 10), SaleOpensAt: time.Now(), MaxSeatsPerUser: 4,
		Sections: []domain.SectionDraft{{Name: "Depan", PriceIDR: 200_000, Rows: 2, SeatsPerRow: 3}, {Name: "Belakang", PriceIDR: 100_000, Rows: 1, SeatsPerRow: 4}},
	}
	e, err := svc.CreateDraft(t.Context(), draft)
	if err != nil {
		t.Fatal(err)
	}

	// Rancangan hanya terlihat oleh admin.
	if _, err := svc.Get(t.Context(), e.ID, false); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("rancangan terlihat umum: %v", err)
	}
	if _, err := svc.ListSeats(t.Context(), e.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("denah rancangan terlihat umum: %v", err)
	}
	if list, _ := svc.List(t.Context(), false); len(list) != 0 {
		t.Fatalf("katalog berisi rancangan: %+v", list)
	}
	if list, err := svc.List(t.Context(), true); err != nil || len(list) != 1 || len(list[0].Sections) != 2 || list[0].Sections[0].Name != "Depan" || list[0].Sections[0].SeatCount != 6 {
		t.Fatalf("daftar admin: %+v (%v)", list, err)
	}

	if err := svc.Publish(t.Context(), e.ID); err != nil {
		t.Fatal(err)
	}
	if err := svc.Publish(t.Context(), e.ID); !errors.Is(err, domain.ErrAlreadyPublished) {
		t.Fatalf("publikasi kedua: %v", err)
	}
	seats, err := svc.ListSeats(t.Context(), e.ID)
	if err != nil || len(seats) != 10 || seats[0].Label != "A-1" || seats[9].Label != "C-4" || seats[9].PriceIDR != 100_000 {
		t.Fatalf("denah: %+v (%v)", seats, err)
	}
	var raw []byte
	if err := pool.QueryRow(t.Context(), `SELECT payload FROM outbox`).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	var msg events.EventPublished
	if err := json.Unmarshal(raw, &msg); err != nil || len(msg.Seats) != 10 || msg.MaxSeats != 4 || msg.Title != "Konser Uji" {
		t.Fatalf("pesan: %+v (%v)", msg, err)
	}

	// Konser simulasi tidak masuk katalog, tetapi bisa dibuka lewat ID-nya.
	draft.Simulation = true
	sim, err := svc.CreateDraft(t.Context(), draft)
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.Publish(t.Context(), sim.ID); err != nil {
		t.Fatal(err)
	}
	if list, _ := svc.List(t.Context(), false); len(list) != 1 || list[0].ID != e.ID {
		t.Fatalf("katalog: %+v", list)
	}
	if got, err := svc.Get(t.Context(), sim.ID, false); err != nil || !got.Simulation {
		t.Fatalf("konser simulasi: %+v (%v)", got, err)
	}
}

// Denah terbesar harus muat dalam satu pesan NATS (bawaan 1 MB).
func TestDenahTerbesarMuatDiNATS(t *testing.T) {
	pool := testkit.Postgres(t, migrations.Files)
	svc := app.NewService(postgres.NewStore(pool))
	e, err := svc.CreateDraft(t.Context(), domain.Draft{
		Title: "Stadion", Venue: "Stadion", StartsAt: time.Now().AddDate(0, 0, 10), SaleOpensAt: time.Now(), MaxSeatsPerUser: 4,
		Sections: []domain.SectionDraft{{Name: "Semua", PriceIDR: 100_000_000, Rows: 50, SeatsPerRow: 40}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.Publish(t.Context(), e.ID); err != nil {
		t.Fatal(err)
	}
	var size int
	if err := pool.QueryRow(t.Context(), `SELECT octet_length(payload::text) FROM outbox`).Scan(&size); err != nil || size > 900_000 {
		t.Fatalf("ukuran pesan %d byte (%v)", size, err)
	}
	t.Logf("pesan untuk 2.000 kursi: %d byte", size)
}
