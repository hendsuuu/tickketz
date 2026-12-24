// Package redisqueue mengatur giliran masuk ke peta kursi.
//
// Antrean hanya mengatur laju. Bila isi Redis hilang, orang mengantre ulang,
// tetapi kursi tetap tidak bisa terjual ganda karena itu dijaga PostgreSQL.
package redisqueue

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"github.com/redis/go-redis/v9"

	"tickketz/pkg/worker"
)

const (
	eventsKey = "q:events"
	keyTTL    = 24 * time.Hour
	// Browser memperlambat timer di tab yang tidak terlihat sampai satu menit
	// sekali, jadi batas ini harus lebih panjang dari itu.
	goneAfter = 90 * time.Second
)

var (
	//go:embed lua/join.lua
	joinSource string
	//go:embed lua/admit.lua
	admitSource string

	joinScript  = redis.NewScript(joinSource)
	admitScript = redis.NewScript(admitSource)

	waitingGauge = promauto.NewGauge(prometheus.GaugeOpts{Name: "queue_waiting", Help: "Orang yang menunggu di semua antrean."})
	activeGauge  = promauto.NewGauge(prometheus.GaugeOpts{Name: "queue_active", Help: "Orang yang sedang mendapat giliran."})
)

type Queue struct {
	rdb      *redis.Client
	capacity int
	session  time.Duration
}

func New(rdb *redis.Client, capacity int, session time.Duration) *Queue {
	return &Queue{rdb: rdb, capacity: capacity, session: session}
}

func key(eventID uuid.UUID, part string) string {
	return "q:{" + eventID.String() + "}:" + part
}

// Join aman dipanggil berulang kali; posisi pengguna tidak berubah.
// Nilai admittedUntil nol berarti pengguna masih menunggu.
func (q *Queue) Join(ctx context.Context, eventID, userID uuid.UUID) (admittedUntil time.Time, position int64, err error) {
	res, err := joinScript.Run(ctx, q.rdb,
		[]string{key(eventID, "wait"), key(eventID, "active"), key(eventID, "seq"), key(eventID, "seen"), eventsKey},
		userID.String(), time.Now().UnixMilli(), eventID.String(), keyTTL.Milliseconds(),
	).Int64Slice()
	if err != nil {
		return time.Time{}, 0, fmt.Errorf("masuk antrean: %w", err)
	}
	if res[0] > 0 {
		return time.UnixMilli(res[0]), 0, nil
	}
	return time.Time{}, res[1], nil
}

func (q *Queue) Admit(ctx context.Context, eventID uuid.UUID) ([]string, error) {
	admitted, err := admitScript.Run(ctx, q.rdb,
		[]string{key(eventID, "wait"), key(eventID, "active"), key(eventID, "seen"), eventsKey},
		time.Now().UnixMilli(), q.capacity, q.session.Milliseconds(), goneAfter.Milliseconds(),
		eventID.String(), keyTTL.Milliseconds(),
	).StringSlice()
	if err != nil {
		return nil, fmt.Errorf("memberi giliran: %w", err)
	}
	return admitted, nil
}

func (q *Queue) IsAdmitted(ctx context.Context, eventID, userID uuid.UUID) (bool, error) {
	exp, err := q.rdb.ZScore(ctx, key(eventID, "active"), userID.String()).Result()
	if errors.Is(err, redis.Nil) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return int64(exp) > time.Now().UnixMilli(), nil
}

func (q *Queue) Leave(ctx context.Context, eventID, userID uuid.UUID) error {
	_, err := q.rdb.Pipelined(ctx, func(p redis.Pipeliner) error {
		for _, part := range []string{"wait", "active", "seen"} {
			p.ZRem(ctx, key(eventID, part), userID.String())
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("keluar dari antrean: %w", err)
	}
	return nil
}

func (q *Queue) Size(ctx context.Context, eventID uuid.UUID) (waiting, active int64, err error) {
	var w, a *redis.IntCmd
	_, err = q.rdb.Pipelined(ctx, func(p redis.Pipeliner) error {
		w = p.ZCard(ctx, key(eventID, "wait"))
		a = p.ZCount(ctx, key(eventID, "active"), fmt.Sprintf("(%d", time.Now().UnixMilli()), "+inf")
		return nil
	})
	if err != nil {
		return 0, 0, fmt.Errorf("membaca panjang antrean: %w", err)
	}
	return w.Val(), a.Val(), nil
}

func (q *Queue) RunAdmitter(ctx context.Context) error {
	return worker.Every(ctx, "pemberi-giliran", time.Second, func(ctx context.Context) (bool, error) {
		ids, err := q.rdb.SMembers(ctx, eventsKey).Result()
		if err != nil {
			return false, fmt.Errorf("membaca daftar antrean: %w", err)
		}
		var waiting, active int64
		for _, raw := range ids {
			eventID, err := uuid.Parse(raw)
			if err != nil {
				q.rdb.SRem(ctx, eventsKey, raw)
				continue
			}
			if _, err := q.Admit(ctx, eventID); err != nil {
				slog.ErrorContext(ctx, "gagal memberi giliran", "event_id", eventID, "error", err)
				continue
			}
			w, a, err := q.Size(ctx, eventID)
			if err != nil {
				return false, err
			}
			waiting += w
			active += a
		}
		waitingGauge.Set(float64(waiting))
		activeGauge.Set(float64(active))
		return false, nil
	})
}
