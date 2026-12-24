package main

import (
	"context"
	"time"

	"github.com/redis/go-redis/v9"
	"golang.org/x/sync/errgroup"

	bookingv1 "tickketz/gen/booking/v1"
	"tickketz/pkg/bus"
	"tickketz/pkg/dbx"
	"tickketz/pkg/env"
	"tickketz/pkg/grpcx"
	"tickketz/pkg/inbox"
	"tickketz/pkg/ops"
	"tickketz/pkg/outbox"
	"tickketz/pkg/runner"
	"tickketz/services/booking/internal/adapter/consumer"
	"tickketz/services/booking/internal/adapter/grpcserver"
	"tickketz/services/booking/internal/adapter/postgres"
	"tickketz/services/booking/internal/adapter/redisqueue"
	"tickketz/services/booking/internal/app"
	"tickketz/services/booking/migrations"
)

func main() {
	runner.Main("booking", map[string]runner.Command{"serve": serve, "migrate": runner.Migrate(migrations.Files)})
}

func serve(ctx context.Context) error {
	var l env.Loader
	dbURL, natsURL, token := l.String("DATABASE_URL"), l.String("NATS_URL"), l.Secret("INTERNAL_TOKEN")
	redisAddr, redisPassword := l.String("REDIS_ADDR"), l.String("REDIS_PASSWORD")
	capacity := l.Int("QUEUE_CAPACITY", 100, 1, 100_000)
	holdFor, pickFor := l.Duration("HOLD_FOR", 5*time.Minute), l.Duration("PICK_SEATS_FOR", 2*time.Minute)
	if err := l.Err(); err != nil {
		return err
	}

	pool, err := dbx.Open(ctx, dbURL, 30)
	if err != nil {
		return err
	}
	defer pool.Close()
	rdb := redis.NewClient(&redis.Options{Addr: redisAddr, Password: redisPassword})
	defer rdb.Close()
	nc, js, err := bus.Open(ctx, natsURL, "booking")
	if err != nil {
		return err
	}
	defer nc.Close()
	cons, err := bus.Consumer(ctx, js, consumer.Durable, consumer.Subjects...)
	if err != nil {
		return err
	}

	store := postgres.NewStore(pool)
	queue := redisqueue.New(rdb, capacity, pickFor)
	srv := grpcx.NewServer(token)
	bookingv1.RegisterBookingServiceServer(srv, grpcserver.New(app.NewService(store, queue, holdFor)))

	g, ctx := errgroup.WithContext(ctx)
	g.Go(func() error { return grpcx.Serve(ctx, srv) })
	g.Go(func() error { return outbox.Relay(ctx, pool, js) })
	g.Go(func() error { return inbox.Consume(ctx, cons, pool, consumer.Handler(store)) })
	g.Go(func() error { return store.RunExpirer(ctx) })
	g.Go(func() error { return queue.RunAdmitter(ctx) })
	g.Go(func() error {
		return ops.ServeHealth(ctx, map[string]ops.Check{
			"database": pool.Ping,
			"redis":    func(ctx context.Context) error { return rdb.Ping(ctx).Err() },
		})
	})
	return g.Wait()
}
