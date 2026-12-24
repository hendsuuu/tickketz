package testkit

import (
	"context"
	"crypto/rand"
	"io/fs"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nats-io/nats-server/v2/server"
	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"
	"github.com/redis/go-redis/v9"

	"tickketz/pkg/bus"
	"tickketz/pkg/dbx"
)

func need(t testing.TB, name string) string {
	t.Helper()
	v := os.Getenv(name)
	if v != "" {
		return v
	}
	if os.Getenv("REQUIRE_INTEGRATION") != "" {
		t.Fatalf("%s wajib diisi", name)
	}
	t.Skipf("test integrasi dilewati: %s belum diisi (lihat README)", name)
	return ""
}

func Postgres(t testing.TB, migrations fs.FS) *pgxpool.Pool {
	t.Helper()
	admin := need(t, "TEST_DATABASE_URL")
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()

	name := "test_" + strings.ToLower(rand.Text())
	conn, err := pgx.Connect(ctx, admin)
	if err != nil {
		t.Fatalf("menghubungi postgres: %v", err)
	}
	defer conn.Close(ctx)
	if _, err := conn.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatalf("membuat database: %v", err)
	}

	u, err := url.Parse(admin)
	if err != nil {
		t.Fatalf("TEST_DATABASE_URL: %v", err)
	}
	u.Path = "/" + name
	if err := dbx.Migrate(ctx, u.String(), migrations); err != nil {
		t.Fatalf("migrasi: %v", err)
	}
	pool, err := dbx.Open(context.Background(), u.String(), 20)
	if err != nil {
		t.Fatalf("membuka pool: %v", err)
	}
	t.Cleanup(func() {
		pool.Close()
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		conn, err := pgx.Connect(ctx, admin)
		if err != nil {
			return
		}
		defer conn.Close(ctx)
		_, _ = conn.Exec(ctx, "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)")
	})
	return pool
}

func Redis(t testing.TB) *redis.Client {
	t.Helper()
	rdb := redis.NewClient(&redis.Options{Addr: need(t, "TEST_REDIS_ADDR")})
	if err := rdb.Ping(context.Background()).Err(); err != nil {
		t.Fatalf("menghubungi redis: %v", err)
	}
	t.Cleanup(func() { _ = rdb.Close() })
	return rdb
}

func NATS(t testing.TB) (*nats.Conn, jetstream.JetStream) {
	t.Helper()
	srv, err := server.NewServer(&server.Options{
		Host: "127.0.0.1", Port: -1, JetStream: true, StoreDir: t.TempDir(), NoSigs: true, NoLog: true,
	})
	if err != nil {
		t.Fatalf("menyiapkan nats: %v", err)
	}
	srv.Start()
	if !srv.ReadyForConnections(10 * time.Second) {
		t.Fatal("nats tidak siap")
	}
	nc, js, err := bus.Open(context.Background(), srv.ClientURL(), "test")
	if err != nil {
		t.Fatalf("menghubungi nats: %v", err)
	}
	t.Cleanup(func() {
		nc.Close()
		srv.Shutdown()
		srv.WaitForShutdown()
	})
	return nc, js
}

func Eventually(t testing.TB, limit time.Duration, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(limit)
	for time.Now().Before(deadline) {
		if ok() {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatalf("tidak terjadi dalam %s: %s", limit, what)
}
