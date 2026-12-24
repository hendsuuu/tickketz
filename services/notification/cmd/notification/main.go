package main

import (
	"context"
	"os"

	"golang.org/x/sync/errgroup"

	"tickketz/pkg/bus"
	"tickketz/pkg/dbx"
	"tickketz/pkg/env"
	"tickketz/pkg/inbox"
	"tickketz/pkg/ops"
	"tickketz/pkg/runner"
	"tickketz/services/notification/internal/adapter/mailer"
	"tickketz/services/notification/internal/adapter/postgres"
	"tickketz/services/notification/internal/app"
	"tickketz/services/notification/migrations"
)

func main() {
	runner.Main("notification", map[string]runner.Command{"serve": serve, "migrate": runner.Migrate(migrations.Files)})
}

func serve(ctx context.Context) error {
	var l env.Loader
	dbURL, natsURL := l.String("DATABASE_URL"), l.String("NATS_URL")
	cfg := mailer.Config{
		Addr: l.String("SMTP_ADDR"), Username: os.Getenv("SMTP_USERNAME"), Password: os.Getenv("SMTP_PASSWORD"),
		From: l.String("MAIL_FROM"), PublicURL: l.String("PUBLIC_URL"),
	}
	if err := l.Err(); err != nil {
		return err
	}
	sender, err := mailer.New(cfg)
	if err != nil {
		return err
	}

	pool, err := dbx.Open(ctx, dbURL, 5)
	if err != nil {
		return err
	}
	defer pool.Close()
	nc, js, err := bus.Open(ctx, natsURL, "notification")
	if err != nil {
		return err
	}
	defer nc.Close()
	cons, err := bus.Consumer(ctx, js, postgres.Durable, postgres.Subjects...)
	if err != nil {
		return err
	}
	store := postgres.NewStore(pool)

	g, ctx := errgroup.WithContext(ctx)
	g.Go(func() error { return inbox.Consume(ctx, cons, pool, store.Handler) })
	g.Go(func() error { return app.NewService(store, sender).Run(ctx) })
	g.Go(func() error { return ops.ServeHealth(ctx, map[string]ops.Check{"database": pool.Ping}) })
	return g.Wait()
}
