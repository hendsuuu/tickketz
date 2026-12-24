package main

import (
	"context"

	"golang.org/x/sync/errgroup"

	"tickketz/pkg/env"
	"tickketz/pkg/ops"
	"tickketz/pkg/runner"
	"tickketz/services/simulator/internal/run"
)

func main() {
	runner.Main("simulator", map[string]runner.Command{"serve": serve})
}

func serve(ctx context.Context) error {
	var l env.Loader
	gateway, internal, token := l.String("GATEWAY_URL"), l.String("GATEWAY_INTERNAL_URL"), l.Secret("INTERNAL_TOKEN")
	if err := l.Err(); err != nil {
		return err
	}

	g, ctx := errgroup.WithContext(ctx)
	manager := run.NewManager(ctx, gateway, internal, token)
	g.Go(func() error { return ops.Serve(ctx, ":8090", manager.Routes()) })
	g.Go(func() error { return ops.ServeHealth(ctx, nil) })
	err := g.Wait()
	manager.Wait()
	return err
}
