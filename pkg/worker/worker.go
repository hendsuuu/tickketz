package worker

import (
	"context"
	"fmt"
	"log/slog"
	"time"
)

// Every langsung memanggil fn lagi tanpa jeda bila masih ada sisa pekerjaan (more).
func Every(ctx context.Context, name string, interval time.Duration, fn func(context.Context) (more bool, err error)) error {
	for {
		more, err := safely(ctx, fn)
		if ctx.Err() != nil {
			return nil
		}
		if err != nil {
			slog.ErrorContext(ctx, "pekerjaan berkala gagal", "worker", name, "error", err)
		} else if more {
			continue
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(interval):
		}
	}
}

func safely(ctx context.Context, fn func(context.Context) (bool, error)) (more bool, err error) {
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("panic: %v", p)
		}
	}()
	return fn(ctx)
}
