package run

import (
	"context"
	"errors"
	"log/slog"
	"math/rand/v2"
	"time"
)

type Outcome string

const (
	OutcomePaid      Outcome = "paid"
	OutcomeFailed    Outcome = "payment_failed"
	OutcomeAbandoned Outcome = "abandoned"
	OutcomeSoldOut   Outcome = "sold_out"
	OutcomeUnlucky   Outcome = "unlucky" // tiga kali kalah cepat
	OutcomeWaiting   Outcome = "still_waiting"
	OutcomeError     Outcome = "error"
)

type Stage string

const (
	StageQueue Stage = "queue"
	StagePick  Stage = "pick"
	StagePay   Stage = "pay"
	StageDone  Stage = "done"
)

func between(low, high time.Duration) time.Duration {
	return low + rand.N(high-low) // #nosec G404 -- bukan untuk keamanan
}

func (r *Run) buyer(ctx context.Context, c *Client, eventID string) (outcome Outcome) {
	stage := StageQueue
	r.update(func(s *Snapshot) { s.Stages[stage]++ })
	advance := func(next Stage) {
		r.update(func(s *Snapshot) { s.Stages[stage]--; s.Stages[next]++ })
		stage = next
	}
	defer func() {
		advance(StageDone)
		if ctx.Err() != nil && outcome == OutcomeError {
			outcome = OutcomeWaiting
		}
	}()
	failed := func(step string, err error) Outcome {
		if ctx.Err() == nil {
			slog.WarnContext(ctx, "pembeli virtual gagal", "langkah", step, "error", err)
		}
		return OutcomeError
	}

	// Datang bergelombang dalam dua detik pertama, seperti saat penjualan dibuka.
	if err := sleep(ctx, between(0, 2*time.Second)); err != nil {
		return OutcomeWaiting
	}
	for {
		admitted, err := c.JoinQueue(ctx, eventID)
		if err != nil {
			return failed("antre", err)
		}
		if admitted {
			break
		}
		if err := sleep(ctx, between(time.Second, 1500*time.Millisecond)); err != nil {
			return OutcomeWaiting
		}
	}

	advance(StagePick)
	// Giliran selalu dilepas, supaya orang berikutnya tidak menunggu sia-sia.
	defer func() {
		leaveCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		_ = c.LeaveQueue(leaveCtx, eventID)
	}()
	for range 3 {
		if err := sleep(ctx, between(300*time.Millisecond, 1500*time.Millisecond)); err != nil {
			return OutcomeWaiting
		}
		free, err := c.AvailableSeats(ctx, eventID)
		if err != nil {
			return failed("peta kursi", err)
		}
		if len(free) == 0 {
			return OutcomeSoldOut
		}
		rand.Shuffle(len(free), func(i, j int) { free[i], free[j] = free[j], free[i] })
		pick := free[:min(len(free), 1+rand.IntN(4))] // #nosec G404 -- bukan untuk keamanan

		start := time.Now()
		bookingID, err := c.HoldSeats(ctx, eventID, pick)
		r.recordHold(time.Since(start), err)
		if errors.Is(err, ErrSeatTaken) {
			continue
		}
		if err != nil {
			return failed("tahan kursi", err)
		}
		advance(StagePay)
		return r.settle(ctx, c, bookingID, failed)
	}
	return OutcomeUnlucky
}

func (r *Run) settle(ctx context.Context, c *Client, bookingID string, failed func(string, error) Outcome) Outcome {
	roll := rand.IntN(100) // #nosec G404 -- bukan untuk keamanan
	if roll < 5 {
		return OutcomeAbandoned
	}
	if err := sleep(ctx, between(500*time.Millisecond, 2500*time.Millisecond)); err != nil {
		return OutcomeWaiting
	}
	success := roll >= 15
	if err := c.Pay(ctx, bookingID, success); err != nil {
		return failed("bayar", err)
	}
	b, err := c.Settled(ctx, bookingID)
	if err != nil {
		return failed("menunggu hasil", err)
	}
	if b.Status == "paid" {
		r.recordSold(b)
		return OutcomePaid
	}
	return OutcomeFailed
}
