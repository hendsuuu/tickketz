package main

import (
	"context"
	"log/slog"
	"time"

	"golang.org/x/sync/errgroup"

	eventv1 "tickketz/gen/event/v1"
	"tickketz/pkg/bus"
	"tickketz/pkg/dbx"
	"tickketz/pkg/env"
	"tickketz/pkg/grpcx"
	"tickketz/pkg/ops"
	"tickketz/pkg/outbox"
	"tickketz/pkg/runner"
	"tickketz/services/event/internal/adapter/grpcserver"
	"tickketz/services/event/internal/adapter/postgres"
	"tickketz/services/event/internal/app"
	"tickketz/services/event/internal/domain"
	"tickketz/services/event/migrations"
)

func main() {
	runner.Main("event", map[string]runner.Command{
		"serve": serve, "migrate": runner.Migrate(migrations.Files), "seed": seed,
	})
}

func serve(ctx context.Context) error {
	var l env.Loader
	dbURL, natsURL, token := l.String("DATABASE_URL"), l.String("NATS_URL"), l.Secret("INTERNAL_TOKEN")
	if err := l.Err(); err != nil {
		return err
	}

	pool, err := dbx.Open(ctx, dbURL, 10)
	if err != nil {
		return err
	}
	defer pool.Close()
	nc, js, err := bus.Open(ctx, natsURL, "event")
	if err != nil {
		return err
	}
	defer nc.Close()

	srv := grpcx.NewServer(token)
	eventv1.RegisterEventServiceServer(srv, grpcserver.New(app.NewService(postgres.NewStore(pool))))

	g, ctx := errgroup.WithContext(ctx)
	g.Go(func() error { return grpcx.Serve(ctx, srv) })
	g.Go(func() error { return outbox.Relay(ctx, pool, js) })
	g.Go(func() error { return ops.ServeHealth(ctx, map[string]ops.Check{"database": pool.Ping}) })
	return g.Wait()
}

func seed(ctx context.Context) error {
	var l env.Loader
	url := l.String("DATABASE_URL")
	if err := l.Err(); err != nil {
		return err
	}
	pool, err := dbx.Open(ctx, url, 2)
	if err != nil {
		return err
	}
	defer pool.Close()
	store := postgres.NewStore(pool)
	empty, err := store.IsEmpty(ctx)
	if err != nil || !empty {
		return err
	}

	svc := app.NewService(store)
	now := time.Now()
	evening := time.Date(now.Year(), now.Month(), now.Day(), 12, 0, 0, 0, time.UTC) // 19.00 WIB
	for _, d := range []domain.Draft{
		{
			Title: "Senja di Pelabuhan", Venue: "Dermaga Lama, Semarang",
			StartsAt: evening.AddDate(0, 0, 30), SaleOpensAt: now.Add(-time.Hour), MaxSeatsPerUser: 4,
			Sections: []domain.SectionDraft{
				{Name: "Dek Depan", PriceIDR: 850_000, Rows: 3, SeatsPerRow: 12},
				{Name: "Dek Tengah", PriceIDR: 450_000, Rows: 5, SeatsPerRow: 14},
				{Name: "Dek Belakang", PriceIDR: 225_000, Rows: 4, SeatsPerRow: 16},
			},
		},
		{
			Title: "Gamelan Listrik", Venue: "Pendopo Selatan, Yogyakarta",
			StartsAt: evening.AddDate(0, 0, 45), SaleOpensAt: now.Add(-time.Hour), MaxSeatsPerUser: 4,
			Sections: []domain.SectionDraft{
				{Name: "Lesehan", PriceIDR: 350_000, Rows: 4, SeatsPerRow: 10},
				{Name: "Kursi", PriceIDR: 200_000, Rows: 6, SeatsPerRow: 12},
			},
		},
		{
			Title: "Riuh Kota Tua", Venue: "Gudang Rempah, Jakarta",
			StartsAt: evening.AddDate(0, 0, 60), SaleOpensAt: now.AddDate(0, 0, 3), MaxSeatsPerUser: 2,
			Sections: []domain.SectionDraft{
				{Name: "Festival", PriceIDR: 300_000, Rows: 8, SeatsPerRow: 15},
			},
		},
		{
			Title: "Malam Tanpa Listrik", Venue: "Teater Kecil, Bandung",
			StartsAt: evening.AddDate(0, 0, 38), SaleOpensAt: now.Add(-time.Hour), MaxSeatsPerUser: 2,
			Sections: []domain.SectionDraft{
				{Name: "Lantai", PriceIDR: 425_000, Rows: 5, SeatsPerRow: 12},
				{Name: "Balkon", PriceIDR: 275_000, Rows: 3, SeatsPerRow: 14},
			},
		},
		{
			Title: "Gemuruh Timur", Venue: "Lapangan Kota, Surabaya",
			StartsAt: evening.AddDate(0, 0, 52), SaleOpensAt: now.Add(-time.Hour), MaxSeatsPerUser: 4,
			Sections: []domain.SectionDraft{
				{Name: "Depan Panggung", PriceIDR: 750_000, Rows: 3, SeatsPerRow: 14},
				{Name: "Tribun", PriceIDR: 325_000, Rows: 8, SeatsPerRow: 18},
			},
		},
		{
			Title: "Pesta Panen", Venue: "Alun-alun Selatan, Malang",
			StartsAt: evening.AddDate(0, 0, 75), SaleOpensAt: now.AddDate(0, 0, 7), MaxSeatsPerUser: 4,
			Sections: []domain.SectionDraft{
				{Name: "Depan", PriceIDR: 350_000, Rows: 4, SeatsPerRow: 14},
				{Name: "Belakang", PriceIDR: 150_000, Rows: 8, SeatsPerRow: 16},
			},
		},
	} {
		event, err := svc.CreateDraft(ctx, d)
		if err != nil {
			return err
		}
		if err := svc.Publish(ctx, event.ID); err != nil {
			return err
		}
		slog.InfoContext(ctx, "konser contoh dibuat", "judul", event.Title)
	}
	return nil
}
