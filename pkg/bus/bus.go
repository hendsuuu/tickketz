package bus

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"
)

const streamName = "TICKKETZ"

func Connect(url, service string) (*nats.Conn, error) {
	nc, err := nats.Connect(url,
		nats.Name(service),
		nats.MaxReconnects(-1),
		nats.RetryOnFailedConnect(true),
		nats.ReconnectWait(time.Second),
		nats.DisconnectErrHandler(func(_ *nats.Conn, err error) {
			if err != nil {
				slog.Warn("nats terputus", "error", err)
			}
		}),
		nats.ReconnectHandler(func(*nats.Conn) { slog.Info("nats tersambung lagi") }),
	)
	if err != nil {
		return nil, errors.New("NATS_URL tidak valid atau server menolak") // URL bisa memuat password
	}
	return nc, nil
}

func Open(ctx context.Context, url, service string) (*nats.Conn, jetstream.JetStream, error) {
	nc, err := Connect(url, service)
	if err != nil {
		return nil, nil, err
	}
	js, err := ensureStream(ctx, nc)
	if err != nil {
		nc.Close()
		return nil, nil, err
	}
	return nc, js, nil
}

func ensureStream(ctx context.Context, nc *nats.Conn) (jetstream.JetStream, error) {
	js, err := jetstream.New(nc)
	if err != nil {
		return nil, fmt.Errorf("membuka jetstream: %w", err)
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	for {
		_, err = js.CreateOrUpdateStream(ctx, jetstream.StreamConfig{
			Name:       streamName,
			Subjects:   []string{"event.>", "booking.>", "payment.>", "seat.>"},
			Storage:    jetstream.FileStorage,
			Retention:  jetstream.LimitsPolicy,
			MaxAge:     7 * 24 * time.Hour,
			MaxBytes:   1 << 30,
			Duplicates: 2 * time.Minute,
		})
		if err == nil {
			return js, nil
		}
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("menyiapkan stream: %w", err)
		case <-time.After(500 * time.Millisecond):
		}
	}
}

func Consumer(ctx context.Context, js jetstream.JetStream, durable string, subjects ...string) (jetstream.Consumer, error) {
	cons, err := js.CreateOrUpdateConsumer(ctx, streamName, jetstream.ConsumerConfig{
		Durable:        durable,
		FilterSubjects: subjects,
		AckPolicy:      jetstream.AckExplicitPolicy,
		AckWait:        30 * time.Second,
		MaxDeliver:     -1, // batas percobaan diatur paket inbox, yang menyimpan pesan rusak
		MaxAckPending:  256,
	})
	if err != nil {
		return nil, fmt.Errorf("menyiapkan consumer %s: %w", durable, err)
	}
	return cons, nil
}
