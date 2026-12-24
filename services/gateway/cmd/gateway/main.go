package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/netip"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
	"golang.org/x/sync/errgroup"

	bookingv1 "tickketz/gen/booking/v1"
	eventv1 "tickketz/gen/event/v1"
	paymentv1 "tickketz/gen/payment/v1"
	"tickketz/pkg/bus"
	"tickketz/pkg/dbx"
	"tickketz/pkg/env"
	"tickketz/pkg/grpcx"
	"tickketz/pkg/ops"
	"tickketz/pkg/runner"
	"tickketz/pkg/worker"
	"tickketz/services/gateway/internal/auth"
	"tickketz/services/gateway/internal/httpapi"
	"tickketz/services/gateway/internal/ratelimit"
	"tickketz/services/gateway/internal/users"
	"tickketz/services/gateway/migrations"
)

func main() {
	runner.Main("gateway", map[string]runner.Command{
		"serve": serve, "migrate": runner.Migrate(migrations.Files), "create-admin": createAdmin,
	})
}

func createAdmin(ctx context.Context) error {
	var l env.Loader
	dbURL, rawEmail, password := l.String("DATABASE_URL"), l.String("ADMIN_EMAIL"), l.String("ADMIN_PASSWORD")
	if err := l.Err(); err != nil {
		return err
	}
	email, err := auth.NormalizeEmail(rawEmail)
	if err != nil {
		return fmt.Errorf("ADMIN_EMAIL: %w", err)
	}
	if err := auth.CheckPassword(password, email); err != nil {
		return fmt.Errorf("ADMIN_PASSWORD: %w", err)
	}
	pool, err := dbx.Open(ctx, dbURL, 2)
	if err != nil {
		return err
	}
	defer pool.Close()
	hash, err := auth.HashPassword(ctx, password)
	if err != nil {
		return err
	}
	if err := users.NewStore(pool).UpsertAdmin(ctx, email, hash); err != nil {
		return err
	}
	slog.InfoContext(ctx, "akun admin siap")
	return nil
}

func serve(ctx context.Context) error {
	var l env.Loader
	dbURL, natsURL := l.String("DATABASE_URL"), l.String("NATS_URL")
	redisAddr, redisPassword := l.String("REDIS_ADDR"), l.String("REDIS_PASSWORD")
	jwtSecret, token := l.Secret("JWT_SECRET"), l.Secret("INTERNAL_TOKEN")
	eventAddr, bookingAddr, paymentAddr := l.String("EVENT_ADDR"), l.String("BOOKING_ADDR"), l.String("PAYMENT_ADDR")
	public, err := url.Parse(l.String("PUBLIC_URL"))
	if err != nil || (public.Scheme != "https" && public.Scheme != "http") || public.Host == "" {
		l.Fail("PUBLIC_URL harus alamat lengkap, misalnya https://localhost")
	}
	proxies := parsePrefixes(&l, os.Getenv("TRUSTED_PROXIES"))
	if jwtSecret != "" && jwtSecret == token {
		l.Fail("JWT_SECRET dan INTERNAL_TOKEN tidak boleh sama")
	}
	if err := l.Err(); err != nil {
		return err
	}

	pool, err := dbx.Open(ctx, dbURL, 15)
	if err != nil {
		return err
	}
	defer pool.Close()
	rdb := redis.NewClient(&redis.Options{Addr: redisAddr, Password: redisPassword, ContextTimeoutEnabled: true})
	defer rdb.Close()
	nc, err := bus.Connect(natsURL, "gateway")
	if err != nil {
		return err
	}
	defer nc.Close()

	eventConn, err := grpcx.Dial(eventAddr, token)
	if err != nil {
		return err
	}
	defer eventConn.Close()
	bookingConn, err := grpcx.Dial(bookingAddr, token)
	if err != nil {
		return err
	}
	defer bookingConn.Close()
	paymentConn, err := grpcx.Dial(paymentAddr, token)
	if err != nil {
		return err
	}
	defer paymentConn.Close()

	store := users.NewStore(pool)
	hub := httpapi.NewHub(public.Host)
	api := httpapi.New(httpapi.Deps{
		Users: store, Sessions: auth.NewSessions(jwtSecret, rdb), Limiter: ratelimit.New(rdb),
		Events: eventv1.NewEventServiceClient(eventConn), Bookings: bookingv1.NewBookingServiceClient(bookingConn),
		Payments: paymentv1.NewPaymentServiceClient(paymentConn),
		Hub:      hub, TrustedProxies: proxies, SimulatorURL: os.Getenv("SIMULATOR_URL"), InternalToken: token,
	})

	g, ctx := errgroup.WithContext(ctx)
	g.Go(func() error { return ops.Serve(ctx, ":8080", api.Routes()) })
	g.Go(func() error { return ops.Serve(ctx, ":8081", api.InternalRoutes()) })
	g.Go(func() error { return hub.Listen(ctx, nc) })
	g.Go(func() error {
		return worker.Every(ctx, "hapus-pembeli-virtual", time.Hour, func(ctx context.Context) (bool, error) {
			n, err := store.DeleteOldSimulated(ctx)
			return n > 0, err
		})
	})
	g.Go(func() error {
		return ops.ServeHealth(ctx, map[string]ops.Check{
			"database": pool.Ping,
			"redis":    func(ctx context.Context) error { return rdb.Ping(ctx).Err() },
		})
	})
	return g.Wait()
}

func parsePrefixes(l *env.Loader, raw string) []netip.Prefix {
	var out []netip.Prefix
	for _, part := range strings.FieldsFunc(raw, func(r rune) bool { return r == ',' || r == ' ' }) {
		p, err := netip.ParsePrefix(part)
		if err != nil {
			l.Fail("TRUSTED_PROXIES berisi %q yang bukan CIDR", part)
			continue
		}
		out = append(out, p)
	}
	return out
}
