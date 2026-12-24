// Package inbox memproses pesan NATS tepat sekali terhadap database penerima:
// ID pesan dan perubahan datanya disimpan dalam satu transaksi.
package inbox

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nats-io/nats.go/jetstream"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
	"golang.org/x/sync/errgroup"

	"tickketz/pkg/worker"
)

const (
	maxAttempts = 10
	keepFor     = 14 * 24 * time.Hour // dua kali umur pesan di NATS
)

var failures = promauto.NewCounterVec(prometheus.CounterOpts{
	Name: "inbox_failures_total",
	Help: "Pesan yang gagal diproses, per subject.",
}, []string{"subject"})

// Handler mengubah data memakai tx yang diberikan, tidak membuka transaksi sendiri.
type Handler func(ctx context.Context, tx pgx.Tx, subject string, data []byte) error

func Consume(ctx context.Context, cons jetstream.Consumer, pool *pgxpool.Pool, handle Handler) error {
	cc, err := cons.Consume(func(msg jetstream.Msg) { process(ctx, pool, msg, handle) },
		jetstream.PullMaxMessages(64))
	if err != nil {
		return fmt.Errorf("mulai membaca pesan: %w", err)
	}

	// Nama lain, karena callback di atas masih memakai ctx dari goroutine NATS.
	g, groupCtx := errgroup.WithContext(ctx)
	g.Go(func() error {
		return worker.Every(groupCtx, "inbox-bersih", time.Hour, func(ctx context.Context) (bool, error) {
			tag, err := pool.Exec(ctx, `
DELETE FROM inbox WHERE msg_id IN (
  SELECT msg_id FROM inbox WHERE consumed_at < now() - $1::interval LIMIT 5000)`, keepFor)
			return tag.RowsAffected() == 5000, err
		})
	})
	g.Go(func() error {
		<-groupCtx.Done()
		cc.Drain()
		select {
		case <-cc.Closed():
		case <-time.After(15 * time.Second):
		}
		return nil
	})
	return g.Wait()
}

func process(parent context.Context, pool *pgxpool.Pool, msg jetstream.Msg, handle Handler) {
	// Pesan yang sudah mulai diproses diselesaikan walau service sedang dimatikan.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(parent), 10*time.Second)
	defer cancel()

	ctx = otel.GetTextMapPropagator().Extract(ctx, propagation.MapCarrier{"traceparent": msg.Headers().Get("traceparent")})
	ctx, span := otel.Tracer("inbox").Start(ctx, "consume "+msg.Subject(), trace.WithSpanKind(trace.SpanKindConsumer))
	defer span.End()

	msgID := msg.Headers().Get(jetstream.MsgIDHeader)
	err := apply(ctx, pool, msgID, msg, handle)
	if err == nil {
		if err := msg.Ack(); err != nil {
			slog.WarnContext(ctx, "gagal mengonfirmasi pesan", "error", err) // akan dikirim ulang dan disaring inbox
		}
		return
	}

	span.RecordError(err)
	failures.WithLabelValues(msg.Subject()).Inc()
	attempt := uint64(1)
	if meta, metaErr := msg.Metadata(); metaErr == nil {
		attempt = meta.NumDelivered
	}
	slog.ErrorContext(ctx, "gagal memproses pesan", "subject", msg.Subject(), "msg_id", msgID, "percobaan", attempt, "error", err)

	if attempt >= maxAttempts {
		_, saveErr := pool.Exec(ctx, `
INSERT INTO dead_letters (msg_id, subject, payload, error)
VALUES ($1, $2, $3, $4) ON CONFLICT DO NOTHING`,
			msgID, msg.Subject(), msg.Data(), err.Error())
		if saveErr == nil {
			_ = msg.Term()
			return
		}
	}
	_ = msg.NakWithDelay(time.Duration(min(attempt, 15)) * 2 * time.Second) // #nosec G115 -- paling besar 15
}

func apply(ctx context.Context, pool *pgxpool.Pool, msgID string, msg jetstream.Msg, handle Handler) (err error) {
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("panic: %v", p)
		}
	}()
	if msgID == "" {
		return fmt.Errorf("pesan tanpa %s", jetstream.MsgIDHeader)
	}
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `INSERT INTO inbox (msg_id) VALUES ($1) ON CONFLICT DO NOTHING`, msgID)
		if err != nil || tag.RowsAffected() == 0 {
			return err // nil bila pesan ini sudah pernah diproses
		}
		return handle(ctx, tx, msg.Subject(), msg.Data())
	})
}
