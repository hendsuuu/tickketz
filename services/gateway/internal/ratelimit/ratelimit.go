// Package ratelimit membatasi jumlah request per jendela waktu, dihitung di Redis
// supaya berlaku untuk semua salinan gateway.
package ratelimit

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

type Rule struct {
	Name   string
	Limit  int64
	Window time.Duration
	// FailOpen meloloskan request saat Redis tidak bisa dihubungi.
	FailOpen bool
}

var script = redis.NewScript(`
local n = redis.call('INCR', KEYS[1])
if n == 1 then redis.call('PEXPIRE', KEYS[1], ARGV[1]) end
return {n, redis.call('PTTL', KEYS[1])}`)

type Limiter struct{ rdb *redis.Client }

func New(rdb *redis.Client) *Limiter { return &Limiter{rdb: rdb} }

func (l *Limiter) Allow(ctx context.Context, rule Rule, subject string) (ok bool, retryAfter time.Duration, err error) {
	res, err := script.Run(ctx, l.rdb, []string{"rl:" + rule.Name + ":" + subject}, rule.Window.Milliseconds()).Int64Slice()
	if err != nil {
		return rule.FailOpen, time.Second, fmt.Errorf("menghitung rate limit: %w", err)
	}
	return res[0] <= rule.Limit, time.Duration(max(res[1], 0)) * time.Millisecond, nil
}
