package runner

import (
	"context"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"tickketz/pkg/dbx"
	"tickketz/pkg/env"
	"tickketz/pkg/ops"
	"tickketz/pkg/telemetry"
)

type Command func(ctx context.Context) error

func Main(service string, commands map[string]Command) {
	if err := run(service, commands); err != nil {
		slog.Error("berhenti karena error", "error", err)
		os.Exit(1)
	}
}

func run(service string, commands map[string]Command) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	name := "serve"
	if len(os.Args) > 1 {
		name = os.Args[1]
	}
	if name == "healthcheck" {
		return ops.Healthcheck(ctx)
	}
	command, ok := commands[name]
	if !ok {
		return fmt.Errorf("perintah %q tidak dikenal", name)
	}

	stopTelemetry, err := telemetry.Setup(ctx, service)
	if err != nil {
		return err
	}
	defer stopTelemetry()

	slog.InfoContext(ctx, "mulai", "perintah", name)
	err = command(ctx)
	slog.InfoContext(ctx, "selesai", "perintah", name)
	return err
}

func Migrate(files fs.FS) Command {
	return func(ctx context.Context) error {
		var l env.Loader
		url := l.String("DATABASE_URL")
		if err := l.Err(); err != nil {
			return err
		}
		return dbx.Migrate(ctx, url, files)
	}
}
