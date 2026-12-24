package main

import (
	"context"
	"os"

	"golang.org/x/sync/errgroup"

	paymentv1 "tickketz/gen/payment/v1"
	"tickketz/pkg/bus"
	"tickketz/pkg/dbx"
	"tickketz/pkg/env"
	"tickketz/pkg/grpcx"
	"tickketz/pkg/inbox"
	"tickketz/pkg/ops"
	"tickketz/pkg/outbox"
	"tickketz/pkg/runner"
	"tickketz/services/payment/internal/adapter/consumer"
	"tickketz/services/payment/internal/adapter/grpcserver"
	"tickketz/services/payment/internal/adapter/postgres"
	"tickketz/services/payment/internal/adapter/provider"
	"tickketz/services/payment/internal/app"
	"tickketz/services/payment/internal/domain"
	"tickketz/services/payment/migrations"
)

func main() {
	runner.Main("payment", map[string]runner.Command{"serve": serve, "migrate": runner.Migrate(migrations.Files)})
}

func serve(ctx context.Context) error {
	var l env.Loader
	dbURL, natsURL, token := l.String("DATABASE_URL"), l.String("NATS_URL"), l.Secret("INTERNAL_TOKEN")
	var chosen domain.Provider
	switch os.Getenv("PAYMENT_PROVIDER") {
	case "mock":
		chosen = provider.Mock{}
	case "midtrans":
		chosen = provider.NewMidtrans(l.String("MIDTRANS_SERVER_KEY"),
			"https://app.sandbox.midtrans.com", "https://api.sandbox.midtrans.com", l.String("PUBLIC_URL"))
	default:
		l.Fail("PAYMENT_PROVIDER harus mock atau midtrans")
	}
	if err := l.Err(); err != nil {
		return err
	}

	pool, err := dbx.Open(ctx, dbURL, 15)
	if err != nil {
		return err
	}
	defer pool.Close()
	nc, js, err := bus.Open(ctx, natsURL, "payment")
	if err != nil {
		return err
	}
	defer nc.Close()
	cons, err := bus.Consumer(ctx, js, consumer.Durable, consumer.Subjects...)
	if err != nil {
		return err
	}

	store := postgres.NewStore(pool, chosen.Name())
	svc := app.NewService(store, chosen)
	srv := grpcx.NewServer(token)
	paymentv1.RegisterPaymentServiceServer(srv, grpcserver.New(svc))

	g, ctx := errgroup.WithContext(ctx)
	g.Go(func() error { return grpcx.Serve(ctx, srv) })
	g.Go(func() error { return outbox.Relay(ctx, pool, js) })
	g.Go(func() error { return inbox.Consume(ctx, cons, pool, consumer.Handler(store)) })
	g.Go(func() error { return svc.RunRefunder(ctx) })
	g.Go(func() error { return ops.ServeHealth(ctx, map[string]ops.Check{"database": pool.Ping}) })
	return g.Wait()
}
