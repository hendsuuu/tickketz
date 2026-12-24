// Package outbox menyimpan pesan di transaksi yang sama dengan perubahan datanya,
// lalu mengirimkannya ke NATS. Pesan tidak hilang walau service mati di antaranya.
package outbox

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	"golang.org/x/sync/errgroup"

	"tickketz/pkg/worker"
)

const (
	batchSize = 100
	keepFor   = 14 * 24 * time.Hour
)

var oldest = promauto.NewGauge(prometheus.GaugeOpts{
	Name: "outbox_oldest_seconds",
	Help: "Umur pesan tertua yang belum terkirim.",
})

func Enqueue(ctx context.Context, tx pgx.Tx, subject string, payload any) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("menyusun pesan %s: %w", subject, err)
	}
	headers := propagation.MapCarrier{} // membawa trace ke service berikutnya
	otel.GetTextMapPropagator().Inject(ctx, headers)

	_, err = tx.Exec(ctx,
		`INSERT INTO outbox (msg_id, subject, payload, headers) VALUES ($1, $2, $3, $4)`,
		uuid.Must(uuid.NewV7()), subject, body, map[string]string(headers))
	if err != nil {
		return fmt.Errorf("menyimpan pesan %s: %w", subject, err)
	}
	return nil
}

type message struct {
	ID      int64
	MsgID   uuid.UUID
	Subject string
	Payload []byte
	Headers map[string]string
}

func Relay(ctx context.Context, pool *pgxpool.Pool, js jetstream.JetStream) error {
	g, ctx := errgroup.WithContext(ctx)
	g.Go(func() error {
		return worker.Every(ctx, "outbox", 100*time.Millisecond, func(ctx context.Context) (bool, error) {
			n, err := flush(ctx, pool, js)
			return n == batchSize, err
		})
	})
	g.Go(func() error {
		return worker.Every(ctx, "outbox-umur", 5*time.Second, func(ctx context.Context) (bool, error) {
			var seconds float64
			err := pool.QueryRow(ctx, `
SELECT coalesce(extract(epoch FROM now() - min(created_at)), 0)::float8
FROM outbox WHERE published_at IS NULL`).Scan(&seconds)
			oldest.Set(seconds)
			return false, err
		})
	})
	g.Go(func() error {
		return worker.Every(ctx, "outbox-bersih", time.Hour, func(ctx context.Context) (bool, error) {
			tag, err := pool.Exec(ctx, `
DELETE FROM outbox WHERE id IN (
  SELECT id FROM outbox WHERE published_at < now() - $1::interval ORDER BY id LIMIT 5000)`, keepFor)
			return tag.RowsAffected() == 5000, err
		})
	})
	return g.Wait()
}

func flush(ctx context.Context, pool *pgxpool.Pool, js jetstream.JetStream) (sent int, err error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		rows, _ := tx.Query(ctx, `
SELECT id, msg_id, subject, payload, headers FROM outbox
WHERE published_at IS NULL
ORDER BY id
LIMIT $1
FOR UPDATE SKIP LOCKED`, batchSize)
		batch, err := pgx.CollectRows(rows, pgx.RowToStructByPos[message])
		if err != nil || len(batch) == 0 {
			return err
		}

		ids := make([]int64, 0, len(batch))
		for _, m := range batch {
			msg := nats.NewMsg(m.Subject)
			msg.Data = m.Payload
			for k, v := range m.Headers {
				msg.Header.Set(k, v)
			}
			if _, err := js.PublishMsg(ctx, msg, jetstream.WithMsgID(m.MsgID.String())); err != nil {
				return fmt.Errorf("menerbitkan %s: %w", m.Subject, err)
			}
			ids = append(ids, m.ID)
		}
		if _, err := tx.Exec(ctx, `UPDATE outbox SET published_at = now() WHERE id = ANY($1)`, ids); err != nil {
			return fmt.Errorf("menandai terkirim: %w", err)
		}
		sent = len(ids)
		return nil
	})
	return sent, err
}
